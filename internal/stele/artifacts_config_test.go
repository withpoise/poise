package stele

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// @verifies scn.artifactstorage.4f9692b6a217.unit
func TestArtifactStorageConfigRejectsInvalidValuesWithoutEchoingSecrets(t *testing.T) {
	root := fixtureRoot(t)
	const secret = "wJalr-do-not-echo-this-secret"
	valid := `"type": "s3", "region": "eu-west-1", "bucket": "stele-artifacts"`
	for _, test := range []struct {
		fields, want string
	}{
		{
			valid + `, "endpoint": "http://storage.example.com"`,
			"artifactStorage.endpoint may use http only for a loopback host",
		},
		{valid + `, "prefix": "ci/../escape"`, "artifactStorage.prefix must be slash-separated segments"},
		{valid + `, "maxObjectBytes": 5368709121`, "artifactStorage.maxObjectBytes must be between 1 and 5368709120"},
		{valid + `, "secretAccessKey": "` + secret + `"`, "artifactStorage.secretAccessKey is not allowed: " +
			"credentials come only from AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, and AWS_SESSION_TOKEN"},
		{valid + `, "maxUrlExpirySeconds": 43201`, "artifactStorage.maxUrlExpirySeconds must be between 1 and 43200"},
		{valid + `, "maxObjectBytes": "` + secret + `"`, "artifactStorage.maxObjectBytes must be a int64"},
		{
			valid + `, "endpoint": "https://user:` + secret + `@storage.example.com"`,
			"artifactStorage.endpoint must not carry user information, a path, a query, or a fragment",
		},
		{valid + `, "endpoint": "https://storage.example.com/bucket"`, "must not carry user information, a path"},
		{
			valid + `, "endpoint": "ftp://storage.example.com"`,
			"artifactStorage.endpoint must be an https URL with a host",
		},
		{valid + `, "region": "EU West"`, "artifactStorage.region must be a signing region"},
		{`"type": "gcs", "region": "eu-west-1", "bucket": "stele-artifacts"`, "artifactStorage.type must be s3"},
		{valid + `, "bucket": "Stele_Artifacts"`, "artifactStorage.bucket must be a bucket name"},
		{valid + `, "prefix": "ci//double"`, "artifactStorage.prefix must be slash-separated"},
		{valid + `, "mirror": true`, `artifactStorage has the unknown field "mirror"`},
	} {
		writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "demo", "artifactStorage": {`+
			test.fields+`}}`)
		for _, command := range [][]string{{"verify"}, {"test"}, {"artifacts", "push"}, {"ui", "show"}} {
			var stdout, stderr bytes.Buffer
			code := Run(append(command, "--root", root), &stdout, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), test.want) || strings.Contains(stdout.String()+
				stderr.String(), secret) {
				t.Fatalf("%v with %s = %d\n%s%s", command, test.fields, code, stdout.String(), stderr.String())
			}
		}
	}
	for _, raw := range []string{`[]`, `{"type": "s3"} trailing`} {
		if _, err := parseArtifactStorage(json.RawMessage(raw)); err == nil {
			t.Fatalf("%s was accepted", raw)
		}
	}
}

func TestArtifactStorageConfigDefaults(t *testing.T) {
	config, err := parseArtifactStorage(json.RawMessage(`{"type": "s3", "region": "eu-west-1", "bucket": "b-1"}`))
	if err != nil || config.Endpoint != "https://s3.eu-west-1.amazonaws.com" ||
		config.MaxObjectBytes != artifactMaxObjectBytes || config.MaxURLExpirySeconds != artifactMaxURLExpiry {
		t.Fatalf("defaults = %#v %v", config, err)
	}
	if key := config.objectKey("sha256:abc"); key != "sha256/abc" {
		t.Fatalf("key = %s", key)
	}
	target := config.objectURL("sha256/abc")
	if target.String() != "https://b-1.s3.eu-west-1.amazonaws.com/sha256/abc" {
		t.Fatalf("virtual-hosted URL = %s", target)
	}
	for _, endpoint := range []string{"http://localhost:9000", "http://127.0.0.1:9000/", "http://[::1]:9000"} {
		config, err := parseArtifactStorage(json.RawMessage(`{"type": "s3", "region": "auto", "bucket": "b-1", ` +
			`"pathStyle": true, "prefix": "ci/stele_1", "endpoint": "` + endpoint + `"}`))
		if err != nil || strings.HasSuffix(config.Endpoint, "/") ||
			!strings.HasSuffix(config.objectURL(config.objectKey("sha256:abc")).String(),
				"/b-1/ci/stele_1/sha256/abc") {
			t.Fatalf("%s = %#v %v", endpoint, config, err)
		}
	}
	if config, err := parseArtifactStorage(nil); config != nil || err != nil {
		t.Fatalf("no section = %#v %v", config, err)
	}
}

func TestArtifactStoreNeverFollowsARedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "https://elsewhere.invalid/", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	store := artifactStore{config: &ArtifactStorageConfig{
		Endpoint: server.URL, Bucket: "b-1", Region: "auto", PathStyle: true,
	}, signer: sigv4Signer{credentials: artifactCredentials{accessKey: "a", secretKey: "b"}, region: "auto"}}
	if answer := store.exists("sha256/abc"); answer.status != http.StatusTemporaryRedirect || answer.attempts != 1 {
		t.Fatalf("answer = %#v", answer)
	}
	if answer := store.upload("sha256/abc", "/nonexistent/file", "sha256:00", "text/plain", 1); answer.status != 0 ||
		answer.reason != "the local file cannot be read" || answer.attempts != 1 {
		t.Fatalf("unreadable upload = %#v", answer)
	}
}

// @verifies scn.artifactstorage.8758fd405b8c.unit
func TestArtifactStorageConfigChoosesWhenAndHowToUpload(t *testing.T) {
	base := `"type": "s3", "region": "eu-west-1", "bucket": "stele-artifacts"`
	config, err := parseArtifactStorage(json.RawMessage(`{` + base + `}`))
	if err != nil || config.Upload != artifactUploadAuto || config.Compatibility != artifactCompatibleAuto {
		t.Fatalf("defaults = %#v %v", config, err)
	}
	for _, upload := range artifactUploadModes {
		for _, compatibility := range artifactCompatibilityModes {
			config, err := parseArtifactStorage(json.RawMessage(`{` + base + `, "upload": "` + upload +
				`", "compatibility": "` + compatibility + `"}`))
			if err != nil || config.Upload != upload || config.Compatibility != compatibility {
				t.Fatalf("%s %s = %#v %v", upload, compatibility, config, err)
			}
		}
	}
	root := fixtureRoot(t)
	for field, want := range map[string]string{
		`"upload": "always"`:             "artifactStorage.upload must be one of auto, required, manual",
		`"compatibility": "conditional"`: "artifactStorage.compatibility must be one of auto, strict, plain",
	} {
		writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "demo", "artifactStorage": {`+
			base+`, `+field+`}}`)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"artifacts", "push", "--root", root}, &stdout, &stderr); code != 2 ||
			!strings.Contains(stderr.String(), want) {
			t.Fatalf("%s = %d %s", field, code, stderr.String())
		}
	}
}
