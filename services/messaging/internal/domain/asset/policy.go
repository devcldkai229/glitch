package asset

import (
	"errors"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Attachment limits (plan §2, FR-047…FR-049).
const (
	MaxPerMessage     = 10
	MaxFilenameRunes  = 255
	DefaultMaxBytes   = 25 << 20
	UploadQuotaPerHr  = 50
	ScanMaxAttempts   = 5
	PresignTTLSeconds = 300
)

var (
	// ErrContentType rejects a MIME type outside the allowlist.
	ErrContentType = errors.New("asset: content type not allowed")
	// ErrFilename rejects an empty or unusable filename.
	ErrFilename = errors.New("asset: invalid filename")
)

// allowed lists accepted MIME types and whether the browser may render them
// inline. HTML, SVG and other active content are never accepted: a presigned URL
// on the asset origin must not be able to run script.
var allowed = map[string]bool{
	"image/png":       true,
	"image/jpeg":      true,
	"image/gif":       true,
	"image/webp":      true,
	"video/mp4":       true,
	"application/pdf": false,
	"text/plain":      false,
	"application/zip": false,
}

// NormalizeContentType lowercases and drops parameters ("text/plain; charset=utf-8" → "text/plain").
func NormalizeContentType(ct string) string {
	ct, _, _ = strings.Cut(ct, ";")
	return strings.ToLower(strings.TrimSpace(ct))
}

// CheckContentType returns the normalized type if it is allowed.
func CheckContentType(ct string) (string, error) {
	n := NormalizeContentType(ct)
	if _, ok := allowed[n]; !ok {
		return "", ErrContentType
	}
	return n, nil
}

// Inline reports whether a type is served with Content-Disposition: inline.
func Inline(ct string) bool { return allowed[NormalizeContentType(ct)] }

// IsImage reports whether width/height can be read for the type.
func IsImage(ct string) bool { return strings.HasPrefix(NormalizeContentType(ct), "image/") }

// SanitizeFilename keeps only the base name, drops control and bidi-override
// characters, and caps the length. It is display metadata only: object keys are
// always server-generated.
func SanitizeFilename(name string) (string, error) {
	if !utf8.ValidString(name) {
		return "", ErrFilename
	}
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(strings.TrimSpace(name))
	var b strings.Builder
	n := 0
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			continue
		}
		if n == MaxFilenameRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." || out == "/" {
		return "", ErrFilename
	}
	return out, nil
}
