package access

import (
	"slices"
	"strconv"
	"strings"
)

// RevocationSpec is the input ssh-keygen turns into a key revocation list
// on the server: `ssh-keygen -k -u -s ca.pub -f revoked.krl <spec>` adds
// these serials of certificates signed by that CA (spec 3.5, threat A6).
// Serials are listed sorted and once each; zero is never a serial Sign makes
// and is left out, since "serial: 0" has no meaning to ssh-keygen.
func RevocationSpec(serials []uint64) string {
	s := slices.Clone(serials)
	slices.Sort(s)
	s = slices.Compact(s)
	var b strings.Builder
	for _, n := range s {
		if n == 0 {
			continue
		}
		b.WriteString("serial: ")
		b.WriteString(strconv.FormatUint(n, 10))
		b.WriteByte('\n')
	}
	return b.String()
}
