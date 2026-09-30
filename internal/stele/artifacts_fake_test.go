package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Test credentials; outputs are searched for them.
const (
	fakeAccessKey    = "STELETESTACCESSKEY01"
	fakeSecretKey    = "stele-test-secret-do-not-print-0123456789"
	fakeSessionToken = "stele-test-session-token-do-not-print"
	fakeBucket       = "stele-artifacts"
)

// fakeS3 is an in-process, path-style S3 subset: HEAD, PUT with
// If-None-Match, and presigned GET, with signature and expiry checks and
// injected failures.
type fakeS3 struct {
	server  *httptest.Server
	mutex   sync.Mutex
	objects map[string][]byte
	types   map[string]string
	// puts holds the headers of the last PUT of each key.
	puts map[string]http.Header
	log  []string
	// failures maps "METHOD key" to answers given before the real one: a
	// status code, or 0 to drop the connection.
	failures map[string][]int
	// codes maps a status to the error code of an injected answer.
	codes map[int]string
	clock time.Time
	// rejectConditional answers a PUT with If-None-Match or a checksum
	// header 501 NotImplemented, as a service without them may;
	// ignoreIfNoneMatch stores over an existing object anyway.
	rejectConditional, ignoreIfNoneMatch bool
	// hook runs under the lock after a request is logged, to change the
	// bucket between requests.
	hook func(method, key string)
	// answerGet, when set, answers a presigned GET instead of the bucket
	// when it returns true.
	answerGet func(writer http.ResponseWriter, key string) bool
}

func newFakeS3(t *testing.T) *fakeS3 {
	t.Helper()
	fake := &fakeS3{
		objects: map[string][]byte{}, types: map[string]string{}, failures: map[string][]int{},
		puts:  map[string]http.Header{},
		codes: map[int]string{}, clock: time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC),
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	originalNow, originalSleep, originalLookup, originalClient := now, artifactSleep, artifactLookup, artifactHTTPClient
	t.Cleanup(func() {
		now, artifactSleep, artifactLookup, artifactHTTPClient = originalNow, originalSleep, originalLookup,
			originalClient
	})
	// A fresh connection per request keeps the transport from silently
	// retrying a dropped connection, so every attempt is Stele's own.
	artifactHTTPClient = &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: originalClient.CheckRedirect,
	}
	now = func() time.Time { return fake.clock }
	artifactSleep = func(time.Duration) {}
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey,
		"AWS_SESSION_TOKEN": fakeSessionToken,
	})
	return fake
}

// fakeEnvironment looks variables up in a map.
func fakeEnvironment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// config is the storage configuration pointing at the fake.
func (fake *fakeS3) config() *ArtifactStorageConfig {
	return &ArtifactStorageConfig{
		Type: "s3", Endpoint: fake.server.URL, Region: "eu-west-1", Bucket: fakeBucket, Prefix: "ci/stele",
		PathStyle: true, MaxObjectBytes: artifactMaxObjectBytes, MaxURLExpirySeconds: artifactMaxURLExpiry,
	}
}

// with runs a change or a read of the fake's state under its lock, so the
// server goroutine never races the test.
func (fake *fakeS3) with(action func()) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	action()
}

// object and contentType read a stored object and its content type.
func (fake *fakeS3) object(key string) (body []byte, contentType string) {
	fake.with(func() { body, contentType = fake.objects[key], fake.types[key] })
	return body, contentType
}

// requests returns the logged requests.
func (fake *fakeS3) requests() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string{}, fake.log...)
}

func (fake *fakeS3) serve(writer http.ResponseWriter, request *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	key := strings.TrimPrefix(request.URL.Path, "/"+fakeBucket+"/")
	fake.log = append(fake.log, request.Method+" "+key)
	if fake.hook != nil {
		fake.hook(request.Method, key)
	}
	if pending := fake.failures[request.Method+" "+key]; len(pending) > 0 {
		fake.failures[request.Method+" "+key] = pending[1:]
		fake.fail(writer, pending[0])
		return
	}
	if request.Method == http.MethodGet {
		fake.serveLink(writer, request, key)
		return
	}
	if !fake.signedCorrectly(request) {
		fake.fail(writer, http.StatusForbidden)
		return
	}
	switch request.Method {
	case http.MethodHead:
		if _, found := fake.objects[key]; !found {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.WriteHeader(http.StatusOK)
	case http.MethodPut:
		fake.puts[key] = request.Header.Clone()
		body, _ := io.ReadAll(request.Body)
		sum := sha256.Sum256(body)
		switch {
		case hex.EncodeToString(sum[:]) != request.Header.Get("X-Amz-Content-Sha256"):
			fake.fail(writer, http.StatusBadRequest)
		case fake.rejectConditional && (request.Header.Get("If-None-Match") != "" ||
			request.Header.Get("X-Amz-Checksum-Sha256") != ""):
			fake.codes[http.StatusNotImplemented] = "NotImplemented"
			fake.fail(writer, http.StatusNotImplemented)
		case !fake.ignoreIfNoneMatch && request.Header.Get("If-None-Match") == "*" && fake.objects[key] != nil:
			writer.WriteHeader(http.StatusPreconditionFailed)
		default:
			fake.objects[key], fake.types[key] = body, request.Header.Get("Content-Type")
			writer.WriteHeader(http.StatusOK)
		}
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// fail answers with a status and its error code, or drops the connection.
func (fake *fakeS3) fail(writer http.ResponseWriter, status int) {
	if status == 0 {
		if hijacker, ok := writer.(http.Hijacker); ok {
			if connection, _, err := hijacker.Hijack(); err == nil {
				_ = connection.Close()
			}
		}
		return
	}
	code := fake.codes[status]
	if code != "" && status == http.StatusForbidden {
		// A HEAD answer has no body, so a denial's code travels as a header.
		writer.Header().Set("X-Amz-Error-Code", code)
	}
	writer.WriteHeader(status)
	if code != "" {
		_, _ = io.WriteString(writer, "<Error><Code>"+code+"</Code><Message>denied</Message></Error>")
	}
}

// signedCorrectly recomputes the signature of a HEAD or PUT.
func (fake *fakeS3) signedCorrectly(request *http.Request) bool {
	at, err := time.Parse(sigv4TimeFormat, request.Header.Get("X-Amz-Date"))
	if err != nil {
		return false
	}
	headers := map[string]string{}
	for _, name := range []string{"content-type", "if-none-match", "x-amz-checksum-sha256"} {
		if value := request.Header.Get(name); value != "" {
			headers[name] = value
		}
	}
	target := &url.URL{Scheme: "http", Host: request.Host, Path: request.URL.Path}
	signer := sigv4Signer{
		credentials: artifactCredentials{fakeAccessKey, fakeSecretKey, fakeSessionToken}, region: "eu-west-1",
	}
	expected, _ := signer.signRequest(request.Method, target, headers, request.Header.Get("X-Amz-Content-Sha256"), at)
	return expected["authorization"] == request.Header.Get("Authorization")
}

// serveLink answers a presigned GET that is signed correctly and unexpired.
func (fake *fakeS3) serveLink(writer http.ResponseWriter, request *http.Request, key string) {
	query := request.URL.Query()
	at, err := time.Parse(sigv4TimeFormat, query.Get("X-Amz-Date"))
	seconds, _ := strconv.Atoi(query.Get("X-Amz-Expires"))
	if err != nil || fake.clock.After(at.Add(time.Duration(seconds)*time.Second)) {
		fake.fail(writer, http.StatusForbidden)
		return
	}
	target := &url.URL{Scheme: "http", Host: request.Host, Path: request.URL.Path}
	if contentType := query.Get("response-content-type"); contentType != "" {
		target.RawQuery = url.Values{"response-content-type": {contentType}}.Encode()
	}
	signer := sigv4Signer{
		credentials: artifactCredentials{fakeAccessKey, fakeSecretKey, query.Get("X-Amz-Security-Token")},
		region:      "eu-west-1",
	}
	_, signature := signer.presign(target, time.Duration(seconds)*time.Second, at)
	body, found := fake.objects[key]
	switch {
	case signature.Signature != query.Get("X-Amz-Signature"):
		fake.fail(writer, http.StatusForbidden)
	case fake.answerGet != nil && fake.answerGet(writer, key):
	case !found:
		writer.WriteHeader(http.StatusNotFound)
	default:
		writer.Header().Set("Content-Type", choose(query.Get("response-content-type") != "",
			query.Get("response-content-type"), fake.types[key]))
		_, _ = writer.Write(body)
	}
}
