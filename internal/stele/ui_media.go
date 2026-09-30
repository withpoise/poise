package stele

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

// UiMediaRef is one media reference of a capture result. Images carry pixel
// dimensions and recordings a duration; a diff may carry the provider's
// metric and value.
type UiMediaRef struct {
	Ref        string `json:"ref"`
	Digest     string `json:"digest"`
	MediaType  string `json:"mediaType"`
	Bytes      int64  `json:"bytes"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	Metric     string `json:"metric,omitempty"`
	Value      string `json:"value,omitempty"`
	// Remote is where Stele stored the file; an adapter never writes it.
	Remote *ArtifactRemote `json:"remote,omitempty"`
}

// uiMediaTypes lists the allowed media types of each reference role.
var uiMediaTypes = map[string][]string{
	"expected":      {"image/png", "image/jpeg", "image/webp"},
	"actual":        {"image/png", "image/jpeg", "image/webp"},
	"diff":          {"image/png", "image/jpeg", "image/webp"},
	"recording":     {"video/mp4", "video/webm"},
	"accessibility": {"application/json"},
	"interaction":   {"application/json"},
	"thumbnail":     {"image/png", "image/jpeg", "image/webp"},
}

// uiAllowedMediaTypes is every media type a manifest may declare.
var uiAllowedMediaTypes = []string{
	"image/png", "image/jpeg", "image/webp", "video/mp4", "video/webm", "application/json",
}

// mediaMetadataProblem checks a reference's declared metadata against the
// allowlist and the bounds, without reading the file.
//
// @implements req.uiverification.5f8895fc9d58
func mediaMetadataProblem(role string, media UiMediaRef, limits UiLimits) string {
	switch {
	case !contains(uiAllowedMediaTypes, media.MediaType):
		return fmt.Sprintf("media type %q is not allowed", media.MediaType)
	case !contains(uiMediaTypes[role], media.MediaType):
		return fmt.Sprintf("media type %s cannot be a %s reference", media.MediaType, role)
	case !uiDigestPattern.MatchString(media.Digest):
		return "the digest must be sha256:<64 lowercase hex>"
	case media.Bytes <= 0:
		return "the byte size must be positive"
	}
	switch media.MediaType {
	case "video/mp4", "video/webm":
		switch {
		case media.Bytes > limits.RecordingBytes:
			return fmt.Sprintf("%d bytes exceed the recording limit of %d", media.Bytes, limits.RecordingBytes)
		case media.DurationMs <= 0 || media.DurationMs > limits.RecordingMs:
			return fmt.Sprintf("duration %d ms is not between 1 and %d ms", media.DurationMs, limits.RecordingMs)
		}
	case "application/json":
		if media.Bytes > limits.ImageBytes {
			return fmt.Sprintf("%d bytes exceed the limit of %d", media.Bytes, limits.ImageBytes)
		}
	default:
		switch {
		case media.Bytes > limits.ImageBytes:
			return fmt.Sprintf("%d bytes exceed the image limit of %d", media.Bytes, limits.ImageBytes)
		case media.Width <= 0 || media.Height <= 0 || int64(media.Width) > limits.ImagePixels ||
			int64(media.Height) > limits.ImagePixels:
			return fmt.Sprintf("dimensions %dx%d are not between 1 and %d pixels per side", media.Width, media.Height,
				limits.ImagePixels)
		}
	}
	return ""
}

// mediaContentFinding reads a contained reference within its declared size
// and checks its digest and, for an image, its header dimensions. It returns
// the finding code and message, or two empty strings.
func mediaContentFinding(root, role string, media UiMediaRef) (string, string) {
	content, problem, err := readContained(root, media.Ref, media.Bytes)
	switch {
	case problem != "":
		return "UI_REFERENCE_UNSAFE", fmt.Sprintf("%s reference %s is unsafe: %s", role, media.Ref, problem)
	case errors.Is(err, os.ErrNotExist):
		return "UI_MEDIA_DIGEST_MISMATCH", fmt.Sprintf("%s reference %s does not exist", role, media.Ref)
	case err != nil:
		return "UI_MEDIA_DIGEST_MISMATCH", fmt.Sprintf("%s reference %s cannot be read within %d bytes", role,
			media.Ref, media.Bytes)
	case uiContentDigest(content) != media.Digest:
		return "UI_MEDIA_DIGEST_MISMATCH", fmt.Sprintf("%s reference %s does not match its digest %s", role,
			media.Ref, media.Digest)
	}
	if !contains(uiMediaTypes["actual"], media.MediaType) {
		return "", ""
	}
	width, height, ok := imageDimensions(media.MediaType, content)
	switch {
	case !ok:
		return "UI_MEDIA_INVALID", fmt.Sprintf("%s reference %s has no readable %s header", role, media.Ref,
			media.MediaType)
	case width != media.Width || height != media.Height:
		return "UI_MEDIA_INVALID", fmt.Sprintf("%s reference %s is %dx%d, not the declared %dx%d", role, media.Ref,
			width, height, media.Width, media.Height)
	}
	return "", ""
}

// imageDimensions reads an image's pixel size from its header: the PNG IHDR
// chunk, a JPEG start-of-frame marker, or a WebP VP8, VP8L, or VP8X chunk.
// It decodes no pixels.
//
// @implements req.uiverification.5f8895fc9d58
func imageDimensions(mediaType string, content []byte) (int, int, bool) {
	switch mediaType {
	case "image/png":
		return pngDimensions(content)
	case "image/jpeg":
		return jpegDimensions(content)
	default:
		return webpDimensions(content)
	}
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func pngDimensions(content []byte) (int, int, bool) {
	if len(content) < 24 || !bytes.Equal(content[:8], pngSignature) || string(content[12:16]) != "IHDR" {
		return 0, 0, false
	}
	return int(binary.BigEndian.Uint32(content[16:20])), int(binary.BigEndian.Uint32(content[20:24])), true
}

// jpegDimensions walks the JPEG markers to the first start-of-frame marker.
func jpegDimensions(content []byte) (int, int, bool) {
	if len(content) < 4 || content[0] != 0xFF || content[1] != 0xD8 {
		return 0, 0, false
	}
	for offset := 2; offset+4 <= len(content); {
		if content[offset] != 0xFF {
			return 0, 0, false
		}
		marker := content[offset+1]
		length := int(binary.BigEndian.Uint16(content[offset+2 : offset+4]))
		if isJPEGFrameMarker(marker) {
			if offset+9 > len(content) {
				return 0, 0, false
			}
			height := int(binary.BigEndian.Uint16(content[offset+5 : offset+7]))
			width := int(binary.BigEndian.Uint16(content[offset+7 : offset+9]))
			return width, height, true
		}
		if length < 2 {
			return 0, 0, false
		}
		offset += 2 + length
	}
	return 0, 0, false
}

// isJPEGFrameMarker tells whether a marker starts a frame: SOF0 to SOF15
// except DHT (C4), JPG (C8), and DAC (CC).
func isJPEGFrameMarker(marker byte) bool {
	return marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC
}

func webpDimensions(content []byte) (int, int, bool) {
	if len(content) < 30 || string(content[:4]) != "RIFF" || string(content[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(content[12:16]) {
	case "VP8X":
		width := int(content[24]) | int(content[25])<<8 | int(content[26])<<16
		height := int(content[27]) | int(content[28])<<8 | int(content[29])<<16
		return width + 1, height + 1, true
	case "VP8L":
		if content[20] != 0x2F {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(content[21:25])
		return int(bits&0x3FFF) + 1, int(bits>>14&0x3FFF) + 1, true
	case "VP8 ":
		if content[23] != 0x9D || content[24] != 0x01 || content[25] != 0x2A {
			return 0, 0, false
		}
		return int(binary.LittleEndian.Uint16(content[26:28]) & 0x3FFF),
			int(binary.LittleEndian.Uint16(content[28:30]) & 0x3FFF), true
	}
	return 0, 0, false
}
