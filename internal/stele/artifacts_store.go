package stele

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// artifactRetryDelays are the waits before the second and third attempt of
// a request: at most two retries and two seconds per request, so at most
// four seconds for an artifact's HEAD and PUT together.
var artifactRetryDelays = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// artifactSleep waits between attempts; tests replace it.
var artifactSleep = time.Sleep

// artifactHTTPClient sends storage requests. It never follows a redirect, so
// a signed request never reaches another host.
var artifactHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 2 * time.Minute,
		TLSHandshakeTimeout: 30 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// artifactStore speaks the S3 subset Stele needs: HEAD and PUT object.
type artifactStore struct {
	config *ArtifactStorageConfig
	signer sigv4Signer
}

// storeAnswer is how a request ended: its HTTP status, the service's error
// code, the attempts made, and a redacted reason when no answer came.
type storeAnswer struct {
	status   int
	code     string
	attempts int
	reason   string
	// created tells whether a PUT stored the object.
	created bool
}

// denied tells whether the service refused the credentials or the access.
func (answer storeAnswer) denied() bool {
	return answer.status == http.StatusUnauthorized || answer.status == http.StatusForbidden
}

// problem describes a failed answer without any credential, signature,
// header, or link.
func (answer storeAnswer) problem() string {
	if answer.status == 0 {
		return answer.reason
	}
	text := "HTTP " + strconv.Itoa(answer.status)
	if answer.code != "" {
		text += " " + answer.code
	}
	return text
}

// exists sends a signed HEAD for a key.
//
// @implements req.artifactstorage.bd85c6dc64cb
func (store artifactStore) exists(key string) storeAnswer {
	return store.send(func() (*http.Request, error) {
		return store.request(http.MethodHead, key, nil, nil, 0, sha256Empty)
	})
}

// sha256Empty is the SHA-256 of no bytes, the payload hash of a HEAD.
const sha256Empty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// upload sends one signed PUT of a file that must not overwrite an object:
// the payload hash and checksum are the recorded digest, and If-None-Match
// makes a race end in 412.
//
// @implements req.artifactstorage.bd85c6dc64cb
func (store artifactStore) upload(key, path, digest, contentType string, size int64) storeAnswer {
	return store.send(store.putRequest(key, path, digest, contentType, size, true))
}

// putRequest builds the PUT of a file: in the conditional form with the
// checksum header and If-None-Match, in the plain form with neither. Both
// sign the payload hash, so the service rejects other bytes.
func (store artifactStore) putRequest(key, path, digest, contentType string, size int64,
	conditional bool,
) func() (*http.Request, error) {
	hexDigest := strings.TrimPrefix(digest, "sha256:")
	headers := map[string]string{"content-type": contentType}
	if conditional {
		raw, _ := hex.DecodeString(hexDigest)
		headers["if-none-match"] = "*"
		headers["x-amz-checksum-sha256"] = base64.StdEncoding.EncodeToString(raw)
	}
	return func() (*http.Request, error) {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		return store.request(http.MethodPut, key, file, headers, size, hexDigest)
	}
}

// once makes a single attempt, without retries, as a fallback request does.
func (store artifactStore) once(build func() (*http.Request, error)) storeAnswer {
	answer := store.attempt(build)
	answer.attempts = 1
	return answer
}

// rejectsConditional tells whether an answer to a conditional PUT says the
// service does not support its conditional or checksum header.
//
// @implements req.artifactstorage.bd85c6dc64cb
func (answer storeAnswer) rejectsConditional() bool {
	return answer.status == http.StatusNotImplemented || (answer.status == http.StatusBadRequest &&
		contains([]string{"NotImplemented", "InvalidArgument", "InvalidRequest"}, answer.code))
}

// request builds and signs one request for a key.
func (store artifactStore) request(method, key string, body io.ReadCloser, headers map[string]string, size int64,
	payloadHash string,
) (*http.Request, error) {
	target := store.config.objectURL(key)
	signed, _ := store.signer.signRequest(method, target, headers, payloadHash, now())
	// The URL is built from a validated endpoint and key, so it parses.
	request, _ := http.NewRequest(method, target.String(), nil)
	if body != nil {
		request.Body, request.ContentLength = body, size
	}
	for name, value := range signed {
		request.Header.Set(name, value)
	}
	return request, nil
}

// send makes up to three attempts: a network error, 429, and 5xx answers are
// retried; any other answer is final.
//
// @implements req.artifactstorage.894887971121
func (store artifactStore) send(build func() (*http.Request, error)) storeAnswer {
	answer := storeAnswer{}
	for attempt := 0; ; attempt++ {
		answer = store.attempt(build)
		answer.attempts = attempt + 1
		if !retryable(answer) || attempt == len(artifactRetryDelays) {
			return answer
		}
		artifactSleep(artifactRetryDelays[attempt])
	}
}

func (store artifactStore) attempt(build func() (*http.Request, error)) storeAnswer {
	request, err := build()
	if err != nil {
		return storeAnswer{reason: "the local file cannot be read"}
	}
	response, err := artifactHTTPClient.Do(request)
	if err != nil {
		return storeAnswer{reason: "network error: " + redactedNetworkError(err)}
	}
	defer func() { _ = response.Body.Close() }()
	answer := storeAnswer{status: response.StatusCode, code: response.Header.Get("X-Amz-Error-Code")}
	var failure struct {
		Code string `xml:"Code"`
	}
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if answer.code == "" && xml.Unmarshal(body, &failure) == nil {
		answer.code = failure.Code
	}
	return answer
}

// redactedNetworkError keeps the cause of a transport error and drops the
// request URL.
func redactedNetworkError(err error) string {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		err = urlError.Err
	}
	return err.Error()
}

// retryable tells whether an answer is transient.
func retryable(answer storeAnswer) bool {
	switch answer.status {
	case 0:
		return answer.reason != "the local file cannot be read"
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}
