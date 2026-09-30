package stele

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed" // The committed pin is compiled in.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
)

// languagePinJSON is the committed pin of the stele-languages release whose
// adapters every build embeds.
//
//go:embed languages.pin.json
var languagePinJSON []byte

// languagePin names the pinned release and carries its manifest.
type languagePin struct {
	Repository  string           `json:"repository"`
	Tag         string           `json:"tag"`
	Asset       string           `json:"asset"`
	AssetSha256 string           `json:"assetSha256"`
	Manifest    languageManifest `json:"manifest"`
}

// languageManifest is the manifest of a stele-languages release.
type languageManifest struct {
	SchemaVersion    int                       `json:"schemaVersion"`
	Package          string                    `json:"package"`
	Version          string                    `json:"version"`
	BuildRevision    string                    `json:"buildRevision"`
	ConformedTo      string                    `json:"conformedTo"`
	ProtocolVersions []int                     `json:"protocolVersions"`
	Adapters         []languageManifestAdapter `json:"adapters"`
}

// languageManifestAdapter is one adapter of the release.
type languageManifestAdapter struct {
	Name      string                 `json:"name"`
	Version   string                 `json:"version"`
	Runtime   *languageRuntime       `json:"runtime,omitempty"`
	Languages []LanguageDescription  `json:"languages"`
	Files     []languageManifestFile `json:"files"`
}

// languageRuntime is the runtime an adapter's executable file needs.
type languageRuntime struct {
	Node string `json:"node"`
}

// languageManifestFile is one file of an adapter, for one platform or any.
type languageManifestFile struct {
	Path       string `json:"path"`
	Platform   string `json:"platform"`
	Executable bool   `json:"executable"`
	Sha256     string `json:"sha256"`
}

// languageStagingPath is where the build stages the embedded files.
const languageStagingPath = "languages/dist"

var (
	errLanguagesNotEmbedded = errors.New("this stele was built without its language adapters; " +
		"build it with `npm run build`, which embeds the pinned stele-languages release")
	// languageFiles are the embedded adapter files; tests replace them.
	languageFiles fs.FS = embeddedLanguageFiles
	// languagePlatform is the platform whose files this executable embeds.
	languagePlatform = runtime.GOOS + "-" + runtime.GOARCH
	// languageCacheDirectory is where built-in adapters are extracted.
	languageCacheDirectory = defaultLanguageCacheDirectory
	// languagePinData is the pin the built-in adapters come from.
	languagePinData = languagePinJSON
)

// pinnedLanguages decodes the committed pin.
func pinnedLanguages() languagePin {
	var pin languagePin
	if err := json.Unmarshal(languagePinData, &pin); err != nil {
		panic(fmt.Sprintf("the committed language pin is invalid: %v", err))
	}
	return pin
}

// builtInLanguageAdapter is a pinned adapter for this executable's platform:
// its executable file and the notices that travel with it.
type builtInLanguageAdapter struct {
	manifest   languageManifestAdapter
	executable languageManifestFile
	notices    []languageManifestFile
}

// builtInLanguageAdapters selects, for every pinned adapter, the one
// executable file whose platform is this executable's or any, and the other
// files of those platforms, by the manifest's platform and executable fields.
//
// @implements req.languageadapters.bbf7276fccca Select each adapter's executable by platform and executable
func builtInLanguageAdapters() map[string]builtInLanguageAdapter {
	adapters := map[string]builtInLanguageAdapter{}
	for _, adapter := range pinnedLanguages().Manifest.Adapters {
		builtIn := builtInLanguageAdapter{manifest: adapter}
		executables := 0
		for _, file := range adapter.Files {
			if file.Platform != languagePlatform && file.Platform != "any" {
				continue
			}
			if file.Executable {
				builtIn.executable = file
				executables++
			} else {
				builtIn.notices = append(builtIn.notices, file)
			}
		}
		if executables == 1 {
			adapters[adapter.Name] = builtIn
		}
	}
	return adapters
}

// defaultLanguageCacheDirectory is the user cache directory's stele folder,
// or one in the system temporary directory when there is none.
func defaultLanguageCacheDirectory() string {
	if directory, err := os.UserCacheDir(); err == nil {
		return filepath.Join(directory, "stele", "languages")
	}
	return filepath.Join(os.TempDir(), "stele-languages")
}

// extract writes the adapter's files into the cache directory named by its
// executable file's SHA-256 and returns the executable file's path. A file
// that is missing or whose content no longer matches its SHA-256 is written
// again from the embedded files, through a temporary file and a rename, so
// concurrent runs never see a partial file.
//
// @implements req.languageadapters.8807cffcf89c
func (adapter builtInLanguageAdapter) extract() (string, error) {
	directory := languageCacheDirectory()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		directory = filepath.Join(os.TempDir(), "stele-languages")
	}
	directory = filepath.Join(directory, adapter.executable.Sha256)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", fmt.Errorf("extract the %s language adapter: %w", adapter.manifest.Name, err)
	}
	for _, file := range append([]languageManifestFile{adapter.executable}, adapter.notices...) {
		if err := extractLanguageFile(directory, file); err != nil {
			return "", fmt.Errorf("extract the %s language adapter: %w", adapter.manifest.Name, err)
		}
	}
	return filepath.Join(directory, path.Base(adapter.executable.Path)), nil
}

// extractLanguageFile makes one extracted file match its SHA-256.
func extractLanguageFile(directory string, file languageManifestFile) error {
	target := filepath.Join(directory, path.Base(file.Path))
	if current, err := os.ReadFile(target); err == nil && sha256Hex(current) == file.Sha256 {
		return nil
	}
	compressed, err := fs.ReadFile(languageFiles, path.Join(languageStagingPath, file.Platform, file.Sha256+".gz"))
	if err != nil {
		return errLanguagesNotEmbedded
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return fmt.Errorf("%s: %w", file.Path, err)
	}
	content, err := io.ReadAll(reader)
	if err != nil || sha256Hex(content) != file.Sha256 {
		return fmt.Errorf("the embedded %s does not match its pinned SHA-256", file.Path)
	}
	mode := os.FileMode(0o644)
	if file.Executable {
		mode = 0o755
	}
	temporary, err := os.CreateTemp(directory, ".extract-*")
	if err != nil {
		return err
	}
	_, err = temporary.Write(content)
	err = errors.Join(err, temporary.Close(), os.Chmod(temporary.Name(), mode))
	if err == nil {
		err = os.Rename(temporary.Name(), target)
	}
	if err != nil {
		_ = os.Remove(temporary.Name()) // The failure is reported; a leftover temporary file is harmless.
	}
	return err
}

func sha256Hex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
