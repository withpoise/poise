package stele

import (
	"encoding/binary"
	"strings"
	"testing"
)

// @verifies scn.uiverification.40f66954c8fc.unit
func TestUIMediaMetadataIsBounded(t *testing.T) {
	root := discoveredFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "ui": {"limits": {"recordingMs": 60000, `+
		`"recordingBytes": 1000}}}`)
	recording := uiFlowScope + ".payment.dark-compact.recording"
	for _, test := range []struct {
		name, want string
		edit       func(*UiStoredCapture)
	}{
		{
			"duration", "duration 90000 ms is not between 1 and 60000 ms",
			func(result *UiStoredCapture) { result.Recording.DurationMs = 90000 },
		},
		{
			"bytes", "2000 bytes exceed the recording limit of 1000",
			func(result *UiStoredCapture) { result.Recording.Bytes = 2000 },
		},
		{
			"media type", `media type "text/html" is not allowed`,
			func(result *UiStoredCapture) { result.Recording.MediaType = "text/html" },
		},
		{
			"missing recording", "recording capture " + recording + " has no recording reference",
			func(result *UiStoredCapture) { result.Recording = nil },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			storeMatchedResults(t, root, func(result *UiStoredCapture) {
				if result.Capture == recording {
					test.edit(result)
				}
			})
			_, model := uiContext(t, root)
			capture := flowCapture(t, model, recording)
			if capture.state != "failed" || len(capture.findings) != 1 ||
				capture.findings[0].Code != "UI_MEDIA_INVALID" ||
				!strings.Contains(capture.findings[0].Message, test.want) {
				t.Fatalf("capture = %s %#v", capture.state, capture.findings)
			}
		})
	}
	limits := uiDefaultLimits
	for _, test := range []struct {
		role  string
		media UiMediaRef
		want  string
	}{
		{"actual", UiMediaRef{MediaType: "video/mp4"}, "cannot be a actual reference"},
		{"actual", UiMediaRef{MediaType: "image/png", Digest: "abc"}, "the digest must be"},
		{"actual", UiMediaRef{MediaType: "image/png", Digest: digestOf("x")}, "the byte size must be positive"},
		{
			"actual",
			UiMediaRef{MediaType: "image/png", Digest: digestOf("x"), Bytes: limits.ImageBytes + 1},
			"exceed the image limit",
		},
		{"actual", UiMediaRef{MediaType: "image/webp", Digest: digestOf("x"), Bytes: 1, Width: 1}, "dimensions 1x0"},
		{
			"diff",
			UiMediaRef{MediaType: "image/jpeg", Digest: digestOf("x"), Bytes: 1, Width: 20000, Height: 1},
			"dimensions 20000x1",
		},
		{"accessibility", UiMediaRef{
			MediaType: "application/json", Digest: digestOf("x"),
			Bytes: limits.ImageBytes + 1,
		}, "exceed the limit of"},
		{"recording", UiMediaRef{MediaType: "video/webm", Digest: digestOf("x"), Bytes: 1}, "duration 0 ms"},
	} {
		if problem := mediaMetadataProblem(test.role, test.media, limits); !strings.Contains(problem, test.want) {
			t.Fatalf("%s %#v: %q, want %q", test.role, test.media, problem, test.want)
		}
	}
	if problem := mediaMetadataProblem("interaction", UiMediaRef{
		MediaType: "application/json",
		Digest:    digestOf("x"), Bytes: 2,
	}, limits); problem != "" {
		t.Fatalf("valid JSON result = %q", problem)
	}
}

func TestUIMediaContentIsChecked(t *testing.T) {
	root := fixtureRoot(t)
	good := writeMedia(t, root, "artifacts/ui/a.png", "image/png", pngBytes(390, 844, 1))
	for _, test := range []struct {
		name, code, want string
		media            func() UiMediaRef
	}{
		{"matching", "", "", func() UiMediaRef { return *good }},
		{"missing", "UI_MEDIA_DIGEST_MISMATCH", "does not exist", func() UiMediaRef {
			media := *good
			media.Ref = "artifacts/ui/missing.png"
			return media
		}},
		{"larger", "UI_MEDIA_DIGEST_MISMATCH", "cannot be read within 10 bytes", func() UiMediaRef {
			media := *good
			media.Bytes = 10
			return media
		}},
		{"digest", "UI_MEDIA_DIGEST_MISMATCH", "does not match its digest", func() UiMediaRef {
			media := *good
			media.Digest = digestOf("other")
			return media
		}},
		{"dimensions", "UI_MEDIA_INVALID", "is 390x844, not the declared 10x10", func() UiMediaRef {
			media := *good
			media.Width, media.Height = 10, 10
			return media
		}},
		{"header", "UI_MEDIA_INVALID", "has no readable image/png header", func() UiMediaRef {
			return *writeMedia(t, root, "artifacts/ui/b.png", "image/png", []byte("not a png"))
		}},
		{"unsafe", "UI_REFERENCE_UNSAFE", "is unsafe", func() UiMediaRef {
			media := *good
			media.Ref = "../escape.png"
			return media
		}},
		{"recording", "", "", func() UiMediaRef {
			return *writeMedia(t, root, "artifacts/ui/c.webm", "video/webm", []byte{0x1a})
		}},
	} {
		code, message := mediaContentFinding(root, "actual", test.media())
		if code != test.code || !strings.Contains(message, test.want) {
			t.Fatalf("%s: %s %q", test.name, code, message)
		}
	}
	writeFixture(t, root, "artifacts/ui/directory.png/x", "x")
	if code, message := mediaContentFinding(root, "actual", UiMediaRef{
		Ref:   "artifacts/ui/directory.png",
		Bytes: 10,
	}); code != "UI_MEDIA_DIGEST_MISMATCH" || !strings.Contains(message, "cannot be read") {
		t.Fatalf("directory = %s %q", code, message)
	}
}

func TestUIMediaHeaders(t *testing.T) {
	jpeg := func(segments ...[]byte) []byte {
		content := []byte{0xFF, 0xD8}
		for _, segment := range segments {
			content = append(content, segment...)
		}
		return content
	}
	frame := []byte{0xFF, 0xC0, 0x00, 0x11, 0x08, 0x03, 0x4C, 0x01, 0x86}
	webp := func(chunk string, body []byte) []byte {
		content := append([]byte("RIFF\x00\x00\x00\x00WEBP"), chunk...)
		content = append(content, 0, 0, 0, 0)
		content = append(content, body...)
		for len(content) < 30 {
			content = append(content, 0)
		}
		return content
	}
	lossless := make([]byte, 5)
	lossless[0] = 0x2F
	binary.LittleEndian.PutUint32(lossless[1:], uint32(389)|uint32(843)<<14)
	for _, test := range []struct {
		name, mediaType string
		content         []byte
		width, height   int
		ok              bool
	}{
		{"png", "image/png", pngBytes(390, 844, 0), 390, 844, true},
		{"short png", "image/png", pngBytes(390, 844, 0)[:20], 0, 0, false},
		{"jpeg frame", "image/jpeg", jpeg([]byte{0xFF, 0xE0, 0x00, 0x04, 0x00, 0x00}, frame), 390, 844, true},
		{"jpeg progressive", "image/jpeg", jpeg(append([]byte{0xFF, 0xC2}, frame[2:]...)), 390, 844, true},
		{"jpeg huffman table", "image/jpeg", jpeg([]byte{0xFF, 0xC4, 0x00, 0x02}), 0, 0, false},
		{"jpeg signature", "image/jpeg", []byte{0x00, 0xD8, 0xFF, 0xC0}, 0, 0, false},
		{"jpeg marker", "image/jpeg", jpeg([]byte{0x00, 0xC0, 0x00, 0x04}), 0, 0, false},
		{"jpeg length", "image/jpeg", jpeg([]byte{0xFF, 0xE0, 0x00, 0x01}), 0, 0, false},
		{"jpeg truncated frame", "image/jpeg", jpeg(frame[:6]), 0, 0, false},
		{"webp extended", "image/webp", webp("VP8X", []byte{0, 0, 0, 0, 0x85, 0x01, 0, 0x4B, 0x03, 0}), 390, 844, true},
		{"webp lossless", "image/webp", webp("VP8L", lossless), 390, 844, true},
		{"webp lossless signature", "image/webp", webp("VP8L", []byte{0}), 0, 0, false},
		{
			"webp lossy", "image/webp", webp("VP8 ", []byte{0, 0, 0, 0x9D, 0x01, 0x2A, 0x86, 0x01, 0x4C, 0x03}),
			390, 844, true,
		},
		{"webp lossy signature", "image/webp", webp("VP8 ", []byte{0, 0, 0, 0, 0, 0}), 0, 0, false},
		{"webp chunk", "image/webp", webp("ALPH", nil), 0, 0, false},
		{"webp riff", "image/webp", []byte("RIFX"), 0, 0, false},
	} {
		width, height, ok := imageDimensions(test.mediaType, test.content)
		if width != test.width || height != test.height || ok != test.ok {
			t.Fatalf("%s: %dx%d %v", test.name, width, height, ok)
		}
	}
}
