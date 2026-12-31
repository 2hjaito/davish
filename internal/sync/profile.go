package sync

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"davish/internal/sync/api"
)

// The account's name and picture are the same everywhere the person signs
// in: the website, and Davish on each computer and phone. Each device keeps
// a copy for its lock screen and Settings; the newest change wins, wherever
// it was made.

// ErrBadPicture means the picture is not a PNG, JPEG or WebP under
// api.MaxAvatarBytes.
var ErrBadPicture = errors.New("sync: not a picture the account takes")

// ErrBadName means the name is longer than the account takes or holds a
// control character.
var ErrBadName = errors.New("sync: not a name the account takes")

const maxAccountName = 64

// SetName changes the account's display name; "" removes it. It returns the
// account as read again.
func (a *Auth) SetName(ctx context.Context, name string) (Status, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxAccountName || !utf8.ValidString(name) ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return a.Status(), ErrBadName
	}
	c, tok, _, err := a.session(ctx)
	if err != nil {
		return a.Status(), err
	}
	if err := c.SetName(ctx, tok, name); err != nil {
		return a.Status(), err
	}
	return a.Refresh(ctx), nil
}

// SetAvatar makes picture the account's: a signed upload straight to the
// picture host, then the confirmation. It returns the account as read again.
func (a *Auth) SetAvatar(ctx context.Context, picture []byte) (Status, error) {
	kind := api.ImageType(picture)
	if kind == "" || len(picture) > api.MaxAvatarBytes {
		return a.Status(), ErrBadPicture
	}
	c, tok, _, err := a.session(ctx)
	if err != nil {
		return a.Status(), err
	}
	ticket, err := c.AvatarTicket(ctx, tok)
	if err != nil {
		return a.Status(), err
	}
	version, signature, err := c.UploadAvatar(ctx, ticket, picture, kind)
	if err != nil {
		return a.Status(), err
	}
	if err := c.ConfirmAvatar(ctx, tok, version, signature); err != nil {
		return a.Status(), err
	}
	return a.Refresh(ctx), nil
}

// RemoveAvatar takes the account's picture away. It returns the account as
// read again.
func (a *Auth) RemoveAvatar(ctx context.Context) (Status, error) {
	c, tok, _, err := a.session(ctx)
	if err != nil {
		return a.Status(), err
	}
	if err := c.RemoveAvatar(ctx, tok); err != nil {
		return a.Status(), err
	}
	return a.Refresh(ctx), nil
}

// AvatarImage downloads the account's picture as a data URL, or "" when the
// account has none.
func (a *Auth) AvatarImage(ctx context.Context) (string, error) {
	u := a.Status().Avatar
	if u == "" {
		return "", nil
	}
	a.mu.Lock()
	c, err := a.clientLocked()
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	data, kind, err := c.FetchAvatar(ctx, u)
	if err != nil {
		return "", err
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// PictureFromDataURL reads the bytes of a data:image/…;base64 URL, the form
// the frontend keeps the picture in.
func PictureFromDataURL(u string) ([]byte, error) {
	head, body, ok := strings.Cut(u, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") ||
		len(body) > base64.StdEncoding.EncodedLen(api.MaxAvatarBytes) {
		return nil, ErrBadPicture
	}
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil || api.ImageType(data) == "" {
		return nil, ErrBadPicture
	}
	return data, nil
}

// ProfileErrorCode is the stable code of what went wrong while changing the
// account's name or picture, for the frontend to word.
func ProfileErrorCode(err error) string {
	var e *api.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrBadPicture):
		return "bad_picture"
	case errors.Is(err, ErrBadName):
		return "bad_name"
	case errors.As(err, &e) && e.Code == "email_not_verified":
		return "email_not_verified"
	case errors.As(err, &e) && e.Status == 404:
		return "uploads_off"
	}
	return errorCode(err)
}
