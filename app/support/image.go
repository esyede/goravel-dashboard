package support

import (
	nethttp "net/http"
	"slices"
	"strings"
)

// ImageTypes are the upload formats accepted everywhere (KYC photos,
// banners): JPG, PNG and WebP, recognized from the bytes, never from the
// file name or the client's Content-Type.
var ImageTypes = []string{"image/jpeg", "image/png", "image/webp"}

// Image upload problems SniffImage reports.
const (
	ImageMissing  = "missing"
	ImageTooLarge = "too_large"
	ImageBadType  = "type"
)

// SniffImage checks an upload's size and real content type. It returns the
// content type, or "" and one of the Image* problems.
func SniffImage(data []byte, maxBytes int) (string, string) {
	if len(data) == 0 {
		return "", ImageMissing
	}
	if len(data) > maxBytes {
		return "", ImageTooLarge
	}
	mime := nethttp.DetectContentType(data)
	if i := strings.Index(mime, ";"); i >= 0 {
		mime = mime[:i]
	}
	if !slices.Contains(ImageTypes, mime) {
		return "", ImageBadType
	}

	return mime, ""
}
