package stele

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// sigv4Vector is one committed signing vector.
//
// Provenance: the inputs are Stele's own (a test key, bucket, regions, and
// times). The expected values were derived by the maintainers with an
// independent Python implementation (hmac, hashlib) of Signature Version 4
// for Amazon S3. Both that implementation and this signer were checked
// against the signing examples AWS documents for Amazon S3, which are used
// only as a reference and are not reproduced in this repository.
type sigv4Vector struct {
	Name           string      `json:"name"`
	Kind           string      `json:"kind"`
	AccessKey      string      `json:"accessKey"`
	SecretKey      string      `json:"secretKey"`
	SessionToken   string      `json:"sessionToken"`
	Region         string      `json:"region"`
	Time           string      `json:"time"`
	Method         string      `json:"method"`
	Scheme         string      `json:"scheme"`
	Host           string      `json:"host"`
	Path           string      `json:"path"`
	Query          [][2]string `json:"query"`
	Headers        map[string]string
	PayloadHash    string `json:"payloadHash"`
	ExpiresSeconds int64  `json:"expiresSeconds"`
	Expected       struct {
		CanonicalRequest string `json:"canonicalRequest"`
		StringToSign     string `json:"stringToSign"`
		Signature        string `json:"signature"`
		Authorization    string `json:"authorization"`
		URL              string `json:"url"`
	} `json:"expected"`
}

// @verifies scn.artifactstorage.3f9aaf46d076.unit
func TestSigV4MatchesTheDerivedVectors(t *testing.T) {
	var file struct {
		Provenance string        `json:"provenance"`
		Vectors    []sigv4Vector `json:"vectors"`
	}
	content, err := os.ReadFile(filepath.Join("testdata", "sigv4", "vectors.json"))
	if err != nil || json.Unmarshal(content, &file) != nil || len(file.Vectors) != 3 ||
		!strings.Contains(file.Provenance, "independent Python implementation") {
		t.Fatalf("vectors: %v", err)
	}
	kinds := []string{}
	for _, vector := range file.Vectors {
		at, err := time.Parse(sigv4TimeFormat, vector.Time)
		if err != nil {
			t.Fatal(err)
		}
		signer := sigv4Signer{
			credentials: artifactCredentials{vector.AccessKey, vector.SecretKey, vector.SessionToken},
			region:      vector.Region,
		}
		query := url.Values{}
		for _, pair := range vector.Query {
			query.Add(pair[0], pair[1])
		}
		target := &url.URL{Scheme: vector.Scheme, Host: vector.Host, Path: vector.Path, RawQuery: query.Encode()}
		var got sigv4Signature
		link := ""
		if vector.Kind == "presign" {
			link, got = signer.presign(target, time.Duration(vector.ExpiresSeconds)*time.Second, at)
		} else {
			var headers map[string]string
			headers, got = signer.signRequest(vector.Method, target, vector.Headers, vector.PayloadHash, at)
			if headers["authorization"] != got.Authorization || headers["x-amz-date"] != vector.Time ||
				(vector.SessionToken != "") != (headers["x-amz-security-token"] != "") {
				t.Fatalf("%s headers = %#v", vector.Name, headers)
			}
		}
		expected := vector.Expected
		if got.CanonicalRequest != expected.CanonicalRequest || got.StringToSign != expected.StringToSign ||
			got.Signature != expected.Signature || got.Authorization != expected.Authorization || link != expected.URL {
			t.Fatalf("%s:\n got %#v %s\nwant %#v", vector.Name, got, link, expected)
		}
		kinds = append(kinds, vector.Name)
	}
	if !reflect.DeepEqual(kinds, []string{
		"get-object-with-range", "put-object-with-checksum",
		"presigned-get-with-session",
	}) {
		t.Fatalf("vectors = %v", kinds)
	}
	// The root path and reserved characters encode as S3 expects.
	if canonicalURI(&url.URL{}) != "/" || awsURIEncode("a b/ü~", true) != "a%20b%2F%C3%BC~" {
		t.Fatal("URI encoding")
	}
	if canonicalQuery(url.Values{"b": {"2", "1"}, "a": {"x"}}) != "a=x&b=1&b=2" {
		t.Fatal("query order")
	}
}

// @verifies scn.artifactstorage.dc8edb129de7.unit
func TestArtifactStorageAddsNoDependencies(t *testing.T) {
	modules := readTestFile(t, filepath.Join("..", ".."), "go.mod")
	sums := readTestFile(t, filepath.Join("..", ".."), "go.sum")
	paths := make([]string, 0)
	for line := range strings.SplitSeq(modules+"\n"+sums, "\n") {
		for field := range strings.FieldsSeq(line) {
			if strings.Contains(field, ".") && !strings.HasPrefix(field, "h1:") && !strings.HasPrefix(field, "v") {
				paths = append(paths, strings.ToLower(field))
			}
		}
	}
	for _, path := range paths {
		for _, forbidden := range []string{"aws", "minio", "/s3", "cloud.google", "azure"} {
			if strings.Contains(path, forbidden) {
				t.Fatalf("module %s is a storage dependency", path)
			}
		}
	}
	if len(paths) == 0 {
		t.Fatal("no module paths were read")
	}
	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join("..", ".."), "package.json")),
		&manifest); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.Dependencies, map[string]string{"@fission-ai/openspec": "1.13.0"}) {
		t.Fatalf("runtime dependencies = %v", manifest.Dependencies)
	}
	for _, source := range []string{
		"artifacts_sigv4.go", "artifacts_store.go", "artifacts_push.go", "artifacts_url.go",
		"artifacts_config.go",
	} {
		content := readTestFile(t, ".", source)
		imports := content[strings.Index(content, "import ("):strings.Index(content, "\n)\n")]
		if strings.Contains(imports, ".") && strings.Contains(imports, "github.com") {
			t.Fatalf("%s imports a module: %s", source, imports)
		}
	}
}
