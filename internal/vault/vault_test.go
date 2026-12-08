package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fast keeps tests quick; the real costs are covered by TestDefaultParams.
var fast = Params{Time: 1, Memory: 64, Threads: 1}

func TestRoundTrip(t *testing.T) {
	plain := []byte(`{"servers":[{"name":"prod"}]}`)
	file, err := SealWith(plain, []byte("correct horse"), fast)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, []byte("prod")) {
		t.Fatal("plaintext leaked into the file")
	}
	got, err := Open(file, []byte("correct horse"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q, want %q", got, plain)
	}
}

func TestSealIsRandomised(t *testing.T) {
	a, _ := SealWith([]byte("x"), []byte("correct horse"), fast)
	b, _ := SealWith([]byte("x"), []byte("correct horse"), fast)
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same data are identical: salt or nonce reused")
	}
}

func TestWrongPassphrase(t *testing.T) {
	file, _ := SealWith([]byte("secret"), []byte("correct horse"), fast)
	if _, err := Open(file, []byte("battery staple")); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("err = %v, want ErrDecrypt", err)
	}
}

func TestWeakPassphrase(t *testing.T) {
	if _, err := SealWith([]byte("x"), []byte("short"), fast); !errors.Is(err, ErrWeakPassphrase) {
		t.Fatalf("err = %v, want ErrWeakPassphrase", err)
	}
}

func TestTamper(t *testing.T) {
	file, _ := SealWith([]byte("secret data"), []byte("correct horse"), fast)
	flip := func(mutate func(map[string]any)) []byte {
		var c map[string]any
		_ = json.Unmarshal(file, &c)
		mutate(c)
		out, _ := json.Marshal(c)
		return out
	}
	cases := map[string][]byte{
		"data":   flip(func(m map[string]any) { m["data"] = flipB64(m["data"].(string)) }),
		"nonce":  flip(func(m map[string]any) { m["nonce"] = flipB64(m["nonce"].(string)) }),
		"salt":   flip(func(m map[string]any) { k := m["kdf"].(map[string]any); k["salt"] = flipB64(k["salt"].(string)) }),
		"time":   flip(func(m map[string]any) { m["kdf"].(map[string]any)["t"] = 2 }),
		"memory": flip(func(m map[string]any) { m["kdf"].(map[string]any)["m"] = 128 }),
	}
	for name, bad := range cases {
		if _, err := Open(bad, []byte("correct horse")); !errors.Is(err, ErrDecrypt) {
			t.Errorf("%s: err = %v, want ErrDecrypt", name, err)
		}
	}
}

// flipB64 changes the first character of a base64 string to another valid
// one, which changes the decoded bytes.
func flipB64(s string) string {
	if s[0] == 'A' {
		return "B" + s[1:]
	}
	return "A" + s[1:]
}

func TestNotAVault(t *testing.T) {
	for name, in := range map[string]string{
		"empty":      "",
		"garbage":    "\x00\x01\x02",
		"other json": `{"hello":"world"}`,
		"truncated":  `{"format":"davish-vault","version":1,"kdf":{"alg":"arg`,
		"bad alg":    `{"format":"davish-vault","version":1,"kdf":{"alg":"md5","t":1,"m":64,"p":1,"salt":"AAAAAAAAAAAAAAAAAAAAAA=="},"nonce":"","data":""}`,
	} {
		if _, err := Open([]byte(in), []byte("correct horse")); !errors.Is(err, ErrNotVault) {
			t.Errorf("%s: err = %v, want ErrNotVault", name, err)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	in := `{"format":"davish-vault","version":99}`
	if _, err := Open([]byte(in), []byte("correct horse")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}

// A hostile file must not be able to ask for huge memory or time.
func TestHostileCosts(t *testing.T) {
	file, _ := SealWith([]byte("x"), []byte("correct horse"), fast)
	for _, patch := range []string{`"m":64`, `"t":1`, `"p":1`} {
		var bad string
		switch patch {
		case `"m":64`:
			bad = strings.Replace(string(file), patch, `"m":4000000`, 1)
		case `"t":1`:
			bad = strings.Replace(string(file), patch, `"t":4000000`, 1)
		default:
			bad = strings.Replace(string(file), patch, `"p":200`, 1)
		}
		if bad == string(file) {
			t.Fatalf("test file has no %s", patch)
		}
		if _, err := Open([]byte(bad), []byte("correct horse")); !errors.Is(err, ErrNotVault) {
			t.Errorf("%s: err = %v, want ErrNotVault", patch, err)
		}
	}
}

func TestDefaultParams(t *testing.T) {
	file, err := Seal([]byte("x"), []byte("correct horse"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file, []byte("correct horse")); err != nil {
		t.Fatal(err)
	}
}

func TestTooLarge(t *testing.T) {
	if _, err := SealWith(make([]byte, MaxSize+1), []byte("correct horse"), fast); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
