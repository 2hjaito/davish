//go:build darwin && !ios

package transfer

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// setxattr is unix.Setxattr; tests make it fail.
var setxattr = unix.Setxattr

// quarantine marks a file or folder a download writes as from the
// internet, as browsers do, so Gatekeeper checks it before it opens. A
// volume that keeps no extended attributes cannot hold the mark, which is
// no error; any other refusal is returned for the caller to log.
func quarantine(p string) error {
	v := fmt.Sprintf("0081;%08x;Davish;", time.Now().Unix())
	err := setxattr(p, "com.apple.quarantine", []byte(v), unix.XATTR_NOFOLLOW)
	if errors.Is(err, unix.ENOTSUP) {
		return nil
	}
	return err
}
