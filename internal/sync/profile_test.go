package sync

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"davish/internal/sync/api"
)

var onePixelPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

func TestPictureFromDataURL(t *testing.T) {
	good := "data:image/png;base64," + base64.StdEncoding.EncodeToString(onePixelPNG)
	if data, err := PictureFromDataURL(good); err != nil || string(data) != string(onePixelPNG) {
		t.Fatalf("PictureFromDataURL(png) = %d bytes, %v", len(data), err)
	}
	for _, bad := range []string{
		"",
		"https://res.cloudinary.com/a.png",
		"data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte("<b>hi</b>")),
		"data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<svg onload=x>")),
		"data:image/png;base64,not base64!",
		"data:image/png," + string(onePixelPNG),
		"data:image/png;base64," + strings.Repeat("A", base64.StdEncoding.EncodedLen(api.MaxAvatarBytes)+4),
	} {
		if _, err := PictureFromDataURL(bad); !errors.Is(err, ErrBadPicture) {
			t.Errorf("PictureFromDataURL(%.40q) = %v", bad, err)
		}
	}
}

func TestProfileErrorCode(t *testing.T) {
	for err, want := range map[error]string{
		nil:           "",
		ErrBadPicture: "bad_picture",
		ErrBadName:    "bad_name",
		&api.Error{Status: 403, Code: "email_not_verified"}: "email_not_verified",
		&api.Error{Status: 404, Code: "not_found"}:          "uploads_off",
		api.ErrBadResponse: ErrCodeBadServer,
	} {
		if got := ProfileErrorCode(err); got != want {
			t.Errorf("ProfileErrorCode(%v) = %q, want %q", err, got, want)
		}
	}
}
