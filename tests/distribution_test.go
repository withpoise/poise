//go:build integration

package tests

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
)

const (
	githubPackages = "https://npm.pkg.github.com"
	mainPackage    = "@jensvansteen/stele-spec"
	registryToken  = "stand-in-token"
)

// platformPackages maps each platform package to its os and npm cpu.
var platformPackages = map[string][2]string{
	"@jensvansteen/stele-darwin-arm64": {"darwin", "arm64"},
	"@jensvansteen/stele-darwin-x64":   {"darwin", "x64"},
	"@jensvansteen/stele-linux-arm64":  {"linux", "arm64"},
	"@jensvansteen/stele-linux-x64":    {"linux", "x64"},
}

// hostPlatformPackage is the platform package of the machine running the tests.
func hostPlatformPackage() string {
	architecture := runtime.GOARCH
	if architecture == "amd64" {
		architecture = "x64"
	}
	return "@jensvansteen/stele-" + runtime.GOOS + "-" + architecture
}

// packedRelease is the main tarball and the four platform tarballs that one
// real npm pack produced, shared by every test in this process.
type packedRelease struct {
	directory       string
	main            string
	mainFiles       map[string]bool
	platforms       map[string]string
	manifestChanged bool
	err             error
}

var (
	releaseOnce   sync.Once
	sharedRelease packedRelease
	releaseRoot   string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if releaseRoot != "" {
		_ = os.RemoveAll(releaseRoot)
	}
	os.Exit(code)
}

// packRelease packs the repository once, with its lifecycle scripts, and the
// four platform packages from the binaries that build left in dist/.
func packRelease(t *testing.T) packedRelease {
	t.Helper()
	releaseOnce.Do(func() {
		sharedRelease = buildRelease(testRepositoryRoot(t))
	})
	if sharedRelease.err != nil {
		t.Fatal(sharedRelease.err)
	}
	return sharedRelease
}

func buildRelease(repositoryRoot string) packedRelease {
	directory, err := os.MkdirTemp("", "stele-release-")
	if err != nil {
		return packedRelease{err: err}
	}
	releaseRoot = directory
	release := packedRelease{directory: directory, platforms: map[string]string{}, mainFiles: map[string]bool{}}
	environment := setEnvironmentVariable(testEnvironment(), "NPM_CONFIG_CACHE", filepath.Join(directory, "npm-cache"))
	// Stele runs the tests of each file in its own process, at the same time;
	// packing rewrites package.json and rebuilds dist/, so one pack runs at a
	// time across processes.
	unlock, err := lockPacking()
	if err != nil {
		return packedRelease{err: err}
	}
	defer unlock()
	before, err := os.ReadFile(filepath.Join(repositoryRoot, "package.json"))
	if err != nil {
		return packedRelease{err: err}
	}
	pack := runCommand(repositoryRoot, environment, "npm", "pack", "--json", "--pack-destination", directory)
	if pack.err != nil {
		return packedRelease{err: errors.New("pack Stele: " + pack.err.Error() + "\n" + pack.stderr)}
	}
	after, err := os.ReadFile(filepath.Join(repositoryRoot, "package.json"))
	release.manifestChanged = err != nil || !bytes.Equal(before, after)
	var packed []struct {
		Filename string `json:"filename"`
		Files    []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	// npm wrappers may print notices after the JSON document.
	if err := json.NewDecoder(strings.NewReader(pack.stdout)).Decode(&packed); err != nil || len(packed) != 1 {
		return packedRelease{err: errors.New("decode npm pack output: " + pack.stdout)}
	}
	release.main = filepath.Join(directory, packed[0].Filename)
	for _, file := range packed[0].Files {
		release.mainFiles[file.Path] = true
	}
	platforms := runCommand(repositoryRoot, environment, "node", "scripts/platform-packages.mts", directory)
	if platforms.err != nil {
		return packedRelease{err: errors.New("pack platform packages: " + platforms.stderr)}
	}
	var names []string
	if err := json.Unmarshal([]byte(platforms.stdout), &names); err != nil || len(names) != len(platformPackages) {
		return packedRelease{err: errors.New("decode platform packages: " + platforms.stdout)}
	}
	for _, name := range names {
		path := filepath.Join(directory, name)
		manifest, err := tarballManifest(path)
		if err != nil {
			return packedRelease{err: err}
		}
		release.platforms[manifest.Name] = path
	}
	return release
}

// lockPacking takes an exclusive lock that every test process packing this
// repository shares, and returns its release.
func lockPacking() (func(), error) {
	file, err := os.OpenFile(filepath.Join(os.TempDir(), "stele-test-pack.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}

// packedManifest is the part of a packed package.json the tests read.
type packedManifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Private              *bool             `json:"private"`
	OS                   []string          `json:"os"`
	CPU                  []string          `json:"cpu"`
	Bin                  map[string]string `json:"bin"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	Scripts              map[string]string `json:"scripts"`
	PublishConfig        struct {
		Registry string `json:"registry"`
	} `json:"publishConfig"`
	Repository struct {
		URL string `json:"url"`
	} `json:"repository"`
}

// tarballEntry is one regular file of a package tarball.
type tarballEntry struct {
	content []byte
	mode    int64
}

func readTarball(path string) (map[string]tarballEntry, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	compressed, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	entries := map[string]tarballEntry{}
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		entries[strings.TrimPrefix(header.Name, "package/")] = tarballEntry{content: content, mode: header.Mode}
	}
}

func tarballManifest(path string) (packedManifest, error) {
	var manifest packedManifest
	entries, err := readTarball(path)
	if err != nil {
		return manifest, err
	}
	err = json.Unmarshal(entries["package.json"].content, &manifest)
	return manifest, err
}

func repositoryVersion(t *testing.T) string {
	t.Helper()
	var manifest packedManifest
	readJSONFile(t, filepath.Join(testRepositoryRoot(t), "package.json"), &manifest)
	return manifest.Version
}

// isNativeBinary reports whether content is a Mach-O or ELF executable.
func isNativeBinary(content []byte) bool {
	return bytes.HasPrefix(content, []byte{0x7f, 'E', 'L', 'F'}) ||
		bytes.HasPrefix(content, []byte{0xcf, 0xfa, 0xed, 0xfe})
}

// @verifies scn.distribution.0a23b5e3486f.e2e
func TestPackedManifestsTargetGitHubPackages(t *testing.T) {
	release := packRelease(t)
	if release.manifestChanged {
		t.Error("packing changed the repository's package.json")
	}
	var repository packedManifest
	readJSONFile(t, filepath.Join(testRepositoryRoot(t), "package.json"), &repository)
	if repository.Private == nil || !*repository.Private {
		t.Error("the repository's package.json is not private")
	}
	tarballs := []string{release.main}
	for _, path := range release.platforms {
		tarballs = append(tarballs, path)
	}
	for _, path := range tarballs {
		manifest, err := tarballManifest(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(manifest.Name, "@jensvansteen/") || manifest.Version != repository.Version ||
			manifest.PublishConfig.Registry != githubPackages || manifest.Private != nil ||
			manifest.Repository.URL != "git+https://github.com/jensvansteen/stele.git" {
			t.Errorf("%s has the manifest %+v", filepath.Base(path), manifest)
		}
	}
	main, err := tarballManifest(release.main)
	if err != nil {
		t.Fatal(err)
	}
	if main.Name != mainPackage || len(main.DevDependencies) != 0 {
		t.Errorf("the main manifest is %+v", main)
	}
}

// @verifies scn.distribution.ad07b7ac4a2d.e2e
func TestPackThePlatformPackages(t *testing.T) {
	release := packRelease(t)
	version := repositoryVersion(t)
	mainEntries, err := readTarball(release.main)
	if err != nil {
		t.Fatal(err)
	}
	for path, entry := range mainEntries {
		if isNativeBinary(entry.content) || strings.HasPrefix(path, "dist/") {
			t.Errorf("the main package ships the binary %s", path)
		}
	}
	if !bytes.HasPrefix(mainEntries["bin/stele"].content, []byte("#!/usr/bin/env node\n")) {
		t.Error("the main package's bin/stele is not the launcher")
	}
	main, err := tarballManifest(release.main)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for name := range platformPackages {
		want[name] = version
	}
	if !mapsEqual(main.OptionalDependencies, want) || main.Bin["stele"] != "bin/stele" {
		t.Errorf("the main package's optional dependencies are %v and bin %v", main.OptionalDependencies, main.Bin)
	}
	if len(release.platforms) != len(platformPackages) {
		t.Fatalf("packed platform packages %v", release.platforms)
	}
	for name, path := range release.platforms {
		entries, err := readTarball(path)
		if err != nil {
			t.Fatal(err)
		}
		files := slices.Sorted(func(yield func(string) bool) {
			for file := range entries {
				if !yield(file) {
					return
				}
			}
		})
		if !slices.Equal(files, []string{"LICENSE", "README.md", "bin/stele", "package.json"}) ||
			!isNativeBinary(entries["bin/stele"].content) || entries["bin/stele"].mode&0o111 == 0 {
			t.Errorf("%s contains %v", name, files)
		}
		manifest, err := tarballManifest(path)
		if err != nil {
			t.Fatal(err)
		}
		platform := platformPackages[name]
		if !slices.Equal(manifest.OS, []string{platform[0]}) || !slices.Equal(manifest.CPU, []string{platform[1]}) ||
			manifest.Version != version || manifest.Bin != nil || len(manifest.Scripts) != 0 {
			t.Errorf("%s has the manifest %+v", name, manifest)
		}
		if name == hostPlatformPackage() {
			binary := filepath.Join(t.TempDir(), "stele")
			mustWriteBinary(t, binary, entries["bin/stele"].content)
			requirePackageVersion(t, testRepositoryRoot(t),
				runCommand(t.TempDir(), testEnvironment(), binary, "--version"))
		}
	}
}

func mapsEqual(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func mustWriteBinary(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o755); err != nil {
		t.Fatal(err)
	}
}

// startStandInRegistry serves the given platform tarballs like GitHub
// Packages: packuments and tarballs, only to requests with the token.
func startStandInRegistry(t *testing.T, tarballs map[string]string, forbidden ...string) string {
	t.Helper()
	packuments := map[string][]byte{}
	files := map[string][]byte{}
	refused := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+registryToken {
			http.Error(writer, `{"error":"unauthenticated"}`, http.StatusUnauthorized)
			return
		}
		path := strings.TrimPrefix(request.URL.Path, "/")
		if refused[path] {
			http.Error(writer, `{"error":"permission_denied"}`, http.StatusForbidden)
			return
		}
		if content, found := files[path]; found {
			writer.Header().Set("Content-Type", "application/octet-stream")
			_, _ = writer.Write(content)
			return
		}
		if content, found := packuments[path]; found {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write(content)
			return
		}
		http.Error(writer, `{"error":"not found"}`, http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	for name, path := range tarballs {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := readTarball(path)
		if err != nil {
			t.Fatal(err)
		}
		var manifest map[string]any
		if err := json.Unmarshal(entries["package.json"].content, &manifest); err != nil {
			t.Fatal(err)
		}
		digest := sha512.Sum512(content)
		file := "tarballs/" + filepath.Base(path)
		files[file] = content
		refused[file] = slices.Contains(forbidden, name)
		manifest["dist"] = map[string]string{
			"tarball":   server.URL + "/" + file,
			"integrity": "sha512-" + base64.StdEncoding.EncodeToString(digest[:]),
		}
		version, _ := manifest["version"].(string)
		packument, err := json.Marshal(map[string]any{
			"name": name, "dist-tags": map[string]string{"latest": version},
			"versions": map[string]any{version: manifest},
		})
		if err != nil {
			t.Fatal(err)
		}
		packuments[name] = packument
	}
	return server.URL
}

// newRegistryConsumer creates a consumer project whose .npmrc has the
// documented lines, pointed at the stand-in registry, and returns it with
// the environment that holds the token.
func newRegistryConsumer(t *testing.T, registryURL string) (string, []string) {
	t.Helper()
	working := t.TempDir()
	consumer := filepath.Join(working, "consumer")
	mustCreateDirectory(t, consumer)
	mustWriteFile(t, filepath.Join(consumer, "package.json"),
		"{\"name\":\"consumer\",\"private\":true,\"type\":\"module\"}\n")
	host := strings.TrimPrefix(registryURL, "http:")
	mustWriteFile(t, filepath.Join(consumer, ".npmrc"), "@jensvansteen:registry="+registryURL+"/\n"+
		host+"/:_authToken=${NODE_AUTH_TOKEN}\n")
	environment := setEnvironmentVariable(withoutNPMConfiguration(testEnvironment()), "NPM_CONFIG_CACHE",
		filepath.Join(working, "npm-cache"))
	return consumer, setEnvironmentVariable(environment, "NODE_AUTH_TOKEN", registryToken)
}

// withoutNPMConfiguration drops the npm_config_ variables that `npm run`
// exports to its children, such as `npm_config_loglevel=silent` under
// `--silent` and the repository's `npm_config_local_prefix`, so the consumer's
// npm reads only its own .npmrc and shows its errors.
func withoutNPMConfiguration(environment []string) []string {
	filtered := make([]string, 0, len(environment))
	for _, variable := range environment {
		if !strings.HasPrefix(strings.ToLower(variable), "npm_config_") {
			filtered = append(filtered, variable)
		}
	}
	return filtered
}

// installFromStandInRegistry installs the main tarball into a new consumer
// whose platform packages come from a stand-in registry.
func installFromStandInRegistry(
	t *testing.T, release packedRelease, extra ...string,
) (string, []string, commandResult) {
	t.Helper()
	consumer, environment := newRegistryConsumer(t, startStandInRegistry(t, release.platforms))
	arguments := append([]string{"install", "--no-audit", "--no-fund"}, extra...)
	install := runCommand(consumer, environment, "npm", append(arguments, release.main)...)
	return consumer, environment, install
}

func installedBinary(t *testing.T, consumer string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(consumer, "node_modules", "@jensvansteen", "stele-spec", "bin", "stele"))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func installedPlatformPackages(t *testing.T, consumer string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(consumer, "node_modules", "@jensvansteen"))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Name() != "stele-spec" {
			names = append(names, "@jensvansteen/"+entry.Name())
		}
	}
	return names
}

// @verifies scn.distribution.2803d86a5385.e2e
func TestInstallWithoutLifecycleScripts(t *testing.T) {
	release := packRelease(t)
	consumer, environment, install := installFromStandInRegistry(t, release, "--ignore-scripts")
	requireCommandSuccess(t, "install without scripts", install)
	if !bytes.HasPrefix(installedBinary(t, consumer), []byte("#!/usr/bin/env node\n")) {
		t.Fatal("bin/stele is not the launcher after an install without scripts")
	}
	stele := packageExecutable(consumer, "stele")
	requirePackageVersion(t, testRepositoryRoot(t), runCommand(consumer, environment, stele, "--version"))
	if !isNativeBinary(installedBinary(t, consumer)) {
		t.Fatal("the launcher did not place the native binary")
	}
	requirePackageVersion(t, testRepositoryRoot(t), runCommand(consumer, environment, stele, "--version"))
}

// @verifies scn.distribution.3a42062cce89.e2e
func TestMissingPlatformPackage(t *testing.T) {
	release := packRelease(t)
	missing := hostPlatformPackage()
	others := map[string]string{}
	for name, path := range release.platforms {
		if name != missing {
			others[name] = path
		}
	}
	consumer, environment := newRegistryConsumer(t, startStandInRegistry(t, others))
	install := runCommand(consumer, environment, "npm", "install", "--no-audit", "--no-fund", release.main)
	if install.err == nil || !strings.Contains(install.stderr, missing) ||
		!strings.Contains(install.stderr, "the registry answered HTTP 404") {
		t.Fatalf("install without %s: %v\nstderr:\n%s", missing, install.err, install.stderr)
	}

	// npm skips an optional package it may not download without saying why;
	// the install names the refusal and where to grant access.
	consumer, environment = newRegistryConsumer(t, startStandInRegistry(t, release.platforms, missing))
	install = runCommand(consumer, environment, "npm", "install", "--no-audit", "--no-fund", release.main)
	if install.err == nil || !strings.Contains(install.stderr, "the registry answered HTTP 403") ||
		!strings.Contains(install.stderr, "Manage access at https://github.com/users/jensvansteen/packages/npm/") {
		t.Fatalf("install with %s forbidden: %v\nstderr:\n%s", missing, install.err, install.stderr)
	}

	consumer, environment, install = installFromStandInRegistry(t, release, "--ignore-scripts", "--omit=optional")
	requireCommandSuccess(t, "install without optional dependencies or scripts", install)
	run := runCommand(consumer, environment, packageExecutable(consumer, "stele"), "--version")
	var exitError *exec.ExitError
	if !errors.As(run.err, &exitError) || !strings.Contains(run.stderr, missing) || run.stdout != "" {
		t.Fatalf("launcher without %s: %v\nstderr:\n%s\nstdout:\n%s", missing, run.err, run.stderr, run.stdout)
	}
	if !bytes.HasPrefix(installedBinary(t, consumer), []byte("#!/usr/bin/env node\n")) {
		t.Fatal("a binary was placed without the platform package")
	}
}

// installWithHostPlatform installs a packed main tarball offline together with
// this machine's platform package, packed from the binaries in dist/.
func installWithHostPlatform(t *testing.T, consumer string, environment []string, working, mainTarball string) {
	t.Helper()
	platforms := runCommand(testRepositoryRoot(t), environment, "node", "scripts/platform-packages.mts", working)
	requireCommandSuccess(t, "pack the platform packages", platforms)
	host := strings.TrimPrefix(strings.ReplaceAll(hostPlatformPackage(), "/", "-"), "@")
	requireCommandSuccess(t, "install Stele with its platform package offline", runCommand(consumer, environment,
		"npm", "install", "--offline", "--no-audit", "--no-fund", mainTarball,
		filepath.Join(working, host+"-"+repositoryVersion(t)+".tgz")))
}
