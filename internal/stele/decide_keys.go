package stele

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// decisionKeyIDPattern is the ID of a pinned decision key: 1 to 63 letters,
// digits, hyphens, and dots.
var decisionKeyIDPattern = regexp.MustCompile(`^[A-Za-z0-9.-]{1,63}$`)

// decisionKey is one ed25519 public key a project pins in decisionKeys. A
// retired key refuses new proofs and leaves stored decisions untouched.
type decisionKey struct {
	ID      string
	Key     ed25519.PublicKey
	Retired bool
}

// decisionKeyFields is one element of decisionKeys as written.
type decisionKeyFields struct {
	ID        string `json:"id"`
	PublicKey string `json:"publicKey"`
	Retired   *bool  `json:"retired"`
}

// parseDecisionKeys reads the top-level decisionKeys list strictly: each key
// has a unique ID, the standard base64 encoding of a 32-byte ed25519 public
// key, and an optional retired boolean. Any other shape or field is an error
// that names the key.
//
// @implements req.revieweridentity.da18f5a3e03c
func parseDecisionKeys(raw json.RawMessage) ([]decisionKey, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil {
		return nil, errors.New("invalid decisionKeys in stele.config.json: it must be a list of " +
			`{ "id", "publicKey", "retired"? }`)
	}
	keys := make([]decisionKey, 0, len(elements))
	seen := make(map[string]bool, len(elements))
	for index, element := range elements {
		name := fmt.Sprintf("key #%d", index+1)
		var fields decisionKeyFields
		decodeErr := decodeStrict(element, &fields)
		var named struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(element, &named) == nil && named.ID != "" {
			name = fmt.Sprintf("key %q", named.ID)
		}
		if decodeErr != nil {
			return nil, fmt.Errorf("invalid decisionKeys in stele.config.json: %s: %w", name, decodeErr)
		}
		key, err := decisionKeyOf(fields, seen)
		if err != nil {
			return nil, fmt.Errorf("invalid decisionKeys in stele.config.json: %s: %w", name, err)
		}
		seen[key.ID] = true
		keys = append(keys, key)
	}
	return keys, nil
}

// decisionKeyOf checks one key's fields against the keys seen before it.
func decisionKeyOf(fields decisionKeyFields, seen map[string]bool) (decisionKey, error) {
	if !decisionKeyIDPattern.MatchString(fields.ID) {
		return decisionKey{}, errors.New("id must be 1 to 63 letters, digits, hyphens, or dots")
	}
	if seen[fields.ID] {
		return decisionKey{}, errors.New("the id is used by another key")
	}
	public, err := base64.StdEncoding.DecodeString(fields.PublicKey)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return decisionKey{}, errors.New("publicKey must be the standard base64 encoding of a 32-byte ed25519 " +
			"public key")
	}
	return decisionKey{ID: fields.ID, Key: public, Retired: fields.Retired != nil && *fields.Retired}, nil
}

// projectDecisionKeys reads the pinned keys through the repository files. An
// unreadable or invalid configuration pins none; commands reject an invalid
// one when they read the configuration.
func projectDecisionKeys(files repoFiles, root string) []decisionKey {
	config, err := readConfigFrom(files, root)
	if err != nil {
		return nil
	}
	keys, _ := parseDecisionKeys(config.DecisionKeys)
	return keys
}

// Reasons a proof is not valid.
const (
	proofKeyUnknown     = "unknown key"
	proofKeyRetired     = "retired key"
	proofSignatureFails = "signature does not verify"
)

// checkProof verifies a signature over the canonical bytes of a statement
// with the pinned key it names, and returns "" when the proof is valid or the
// reason it is not: the key is not pinned, it is retired, or the signature
// does not verify.
//
// @implements req.revieweridentity.da18f5a3e03c
func checkProof(keys []decisionKey, proof DecisionProof, canonical []byte) string {
	for _, key := range keys {
		if key.ID != proof.KeyID {
			continue
		}
		signature, err := base64.StdEncoding.DecodeString(proof.Signature)
		switch {
		case key.Retired:
			return proofKeyRetired
		case err != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(key.Key, canonical, signature):
			return proofSignatureFails
		}
		return ""
	}
	return proofKeyUnknown
}
