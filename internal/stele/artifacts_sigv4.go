package stele

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	sigv4Algorithm       = "AWS4-HMAC-SHA256"
	sigv4Service         = "s3"
	sigv4UnsignedPayload = "UNSIGNED-PAYLOAD"
	sigv4TimeFormat      = "20060102T150405Z"
)

// sigv4Signer signs Amazon S3 requests with AWS Signature Version 4. It is
// a pure function of its inputs and the signing time.
type sigv4Signer struct {
	credentials artifactCredentials
	region      string
}

// sigv4Signature is every intermediate value of one signature, so tests can
// compare each with a vector.
type sigv4Signature struct {
	CanonicalRequest string
	StringToSign     string
	Signature        string
	Authorization    string
	SignedHeaders    string
}

// signRequest signs a request with an Authorization header. headers are the
// lower-case request headers to sign besides host, x-amz-date,
// x-amz-content-sha256, and a session token, which it adds. It returns every
// header to send, including Authorization, and the signature's parts.
//
// @implements req.artifactstorage.abb0c14cc0c5
func (signer sigv4Signer) signRequest(method string, target *url.URL, headers map[string]string,
	payloadHash string, at time.Time,
) (map[string]string, sigv4Signature) {
	stamp := at.UTC().Format(sigv4TimeFormat)
	signed := make(map[string]string, len(headers)+4)
	for name, value := range headers {
		signed[strings.ToLower(name)] = value
	}
	signed["host"] = target.Host
	signed["x-amz-date"] = stamp
	signed["x-amz-content-sha256"] = payloadHash
	if signer.credentials.sessionToken != "" {
		signed["x-amz-security-token"] = signer.credentials.sessionToken
	}
	names, canonicalHeaders := canonicalHeaderBlock(signed)
	signature := signer.signature(stamp, strings.Join([]string{
		method, canonicalURI(target), canonicalQuery(target.Query()), canonicalHeaders,
		strings.Join(names, ";"), payloadHash,
	}, "\n"))
	signature.SignedHeaders = strings.Join(names, ";")
	signature.Authorization = sigv4Algorithm + " Credential=" + signer.credentials.accessKey + "/" +
		signer.scope(stamp) + ",SignedHeaders=" + signature.SignedHeaders + ",Signature=" + signature.Signature
	delete(signed, "host")
	signed["authorization"] = signature.Authorization
	return signed, signature
}

// presign returns a presigned GET URL for target, valid for expires from
// at, with the signature's parts. Only the host header is signed and the
// payload is unsigned.
//
// @implements req.artifactstorage.abb0c14cc0c5
func (signer sigv4Signer) presign(target *url.URL, expires time.Duration, at time.Time) (string, sigv4Signature) {
	stamp := at.UTC().Format(sigv4TimeFormat)
	query := target.Query()
	query.Set("X-Amz-Algorithm", sigv4Algorithm)
	query.Set("X-Amz-Credential", signer.credentials.accessKey+"/"+signer.scope(stamp))
	query.Set("X-Amz-Date", stamp)
	query.Set("X-Amz-Expires", strconv.FormatInt(int64(expires/time.Second), 10))
	query.Set("X-Amz-SignedHeaders", "host")
	if signer.credentials.sessionToken != "" {
		query.Set("X-Amz-Security-Token", signer.credentials.sessionToken)
	}
	canonical := canonicalQuery(query)
	signature := signer.signature(stamp, strings.Join([]string{
		"GET", canonicalURI(target), canonical, "host:" + target.Host + "\n", "host", sigv4UnsignedPayload,
	}, "\n"))
	signature.SignedHeaders = "host"
	presigned := *target
	presigned.RawQuery = canonical + "&X-Amz-Signature=" + signature.Signature
	return presigned.String(), signature
}

// signature derives the string to sign and its signature for a canonical
// request.
func (signer sigv4Signer) signature(stamp, canonicalRequest string) sigv4Signature {
	hashed := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		sigv4Algorithm, stamp, signer.scope(stamp), hex.EncodeToString(hashed[:]),
	}, "\n")
	key := []byte("AWS4" + signer.credentials.secretKey)
	for _, part := range []string{stamp[:8], signer.region, sigv4Service, "aws4_request", stringToSign} {
		key = hmacSHA256(key, part)
	}
	return sigv4Signature{
		CanonicalRequest: canonicalRequest, StringToSign: stringToSign, Signature: hex.EncodeToString(key),
	}
}

// scope is the credential scope of a signing time.
func (signer sigv4Signer) scope(stamp string) string {
	return stamp[:8] + "/" + signer.region + "/" + sigv4Service + "/aws4_request"
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

// canonicalHeaderBlock sorts the header names and renders each header with
// its trimmed value, spaces collapsed.
func canonicalHeaderBlock(headers map[string]string) ([]string, string) {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var block strings.Builder
	for _, name := range names {
		block.WriteString(name + ":" + strings.Join(strings.Fields(headers[name]), " ") + "\n")
	}
	return names, block.String()
}

// canonicalURI encodes each path segment once, as S3 expects.
func canonicalURI(target *url.URL) string {
	path := target.Path
	if path == "" {
		return "/"
	}
	return awsURIEncode(path, false)
}

// canonicalQuery sorts the parameters by name, then value, and encodes both.
func canonicalQuery(query url.Values) string {
	pairs := make([][2]string, 0, len(query))
	for name, values := range query {
		for _, value := range values {
			pairs = append(pairs, [2]string{awsURIEncode(name, true), awsURIEncode(value, true)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
	encoded := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		encoded = append(encoded, pair[0]+"="+pair[1])
	}
	return strings.Join(encoded, "&")
}

// awsURIEncode percent-encodes every byte but the unreserved characters,
// and the slash too when encodeSlash is set.
func awsURIEncode(value string, encodeSlash bool) string {
	var encoded strings.Builder
	for _, character := range []byte(value) {
		switch {
		case character >= 'A' && character <= 'Z', character >= 'a' && character <= 'z',
			character >= '0' && character <= '9', strings.IndexByte("-._~", character) >= 0,
			character == '/' && !encodeSlash:
			encoded.WriteByte(character)
		default:
			encoded.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{character})))
		}
	}
	return encoded.String()
}
