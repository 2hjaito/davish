package keyfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const testKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nnot a real key, only bytes to carry\n-----END OPENSSH PRIVATE KEY-----\n"

// cheapParams keep the many derivations of these tests fast under -race;
// cheap lowers the floor to them for one test. The real floor has its own
// tests (TestSealedWeakParams) and the round trip uses DefaultParams.
var cheapParams = Params{Time: 1, Memory: 8 << 10, Threads: 1}

func cheap(t *testing.T) {
	t.Helper()
	old := minParams
	minParams = cheapParams
	t.Cleanup(func() { minParams = old })
}

func sealTest(t *testing.T) ([]byte, []string) {
	t.Helper()
	return sealWith(t, cheapParams)
}

func sealWith(t *testing.T, p Params) ([]byte, []string) {
	t.Helper()
	code, err := NewCode()
	if err != nil {
		t.Fatal(err)
	}
	f, err := Seal("id_phone", []byte(testKey), "SHA256:abc", code, p)
	if err != nil {
		t.Fatal(err)
	}
	return f, code
}

func TestWordListIsEFFLarge(t *testing.T) {
	sum := sha256.Sum256([]byte(effWords))
	if got := hex.EncodeToString(sum[:]); got != "6d557f0693958fb5e650b68b5bee585eb82cf4da32965505c789e924743bc522" {
		t.Fatalf("word list changed: %s", got)
	}
	list, index := words()
	if len(list) != 7776 || len(index) != 7776 {
		t.Fatalf("%d words, %d distinct", len(list), len(index))
	}
}

func TestSealedRoundTrip(t *testing.T) {
	f, code := sealWith(t, DefaultParams)
	if !IsSealed(f) || IsSealed([]byte(testKey)) {
		t.Fatal("IsSealed does not tell the two apart")
	}
	info, err := Peek(f)
	if err != nil || info.Fingerprint != "SHA256:abc" {
		t.Fatalf("Peek = %+v, %v", info, err)
	}
	// Typed differently: capitals, commas, extra spaces.
	typed := "  " + strings.ToUpper(strings.Join(code, ", ")) + "\n"
	var o Opener
	got, err := o.Open(f, typed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "id_phone" || string(got.Key) != testKey || got.Fingerprint != "SHA256:abc" {
		t.Fatalf("opened %+v", got)
	}
}

// fieldNames matches the JSON field names of a sealed file.
var fieldNames = regexp.MustCompile(`"[A-Za-z]+":`)

// codeWordIn returns a word of code (five letters or more) that f holds,
// or "". The format's own words are not the code: "fingerprint" holds
// "print", and a code with that word failed the check now and then. Only
// what the fields hold is searched.
func codeWordIn(f []byte, code []string) string {
	held := fieldNames.ReplaceAll(f, nil)
	for _, fixed := range []string{SealedFormat, "argon2id"} {
		held = bytes.ReplaceAll(held, []byte(fixed), nil)
	}
	for _, w := range code {
		if len(w) >= 5 && bytes.Contains(held, []byte(w)) {
			return w
		}
	}
	return ""
}

func TestSealedFileHoldsNoCode(t *testing.T) {
	cheap(t)
	f, code := sealTest(t)
	if w := codeWordIn(f, code); w != "" {
		t.Fatalf("the file holds the code word %q", w)
	}
	if bytes.Contains(f, []byte("OPENSSH")) {
		t.Fatal("the file holds the key in the clear")
	}
	// A code with a word of the format itself, as failed on main (run
	// 53087001749): the check must not mistake the field name for it.
	code = []string{"print", "sealed", "format", "nonce", "version", "memory"}
	f, err := Seal("id_phone", []byte(testKey), "SHA256:abc", code, cheapParams)
	if err != nil {
		t.Fatal(err)
	}
	if w := codeWordIn(f, code); w != "" {
		t.Fatalf("a field name taken for the code word %q", w)
	}
	// And a code that is there is still found.
	if codeWordIn(append(f, []byte(`"x":"print"`)...), code) != "print" {
		t.Fatal("the check finds nothing")
	}
}

func wrongCode(code []string) string {
	w := append([]string(nil), code...)
	if w[0] == "abacus" {
		w[0] = "zoom"
	} else {
		w[0] = "abacus"
	}
	return strings.Join(w, " ")
}

func TestSealedWrongCodeTries(t *testing.T) {
	cheap(t)
	f, code := sealTest(t)
	var o Opener
	for i := 1; i < MaxTries; i++ {
		_, err := o.Open(f, wrongCode(code))
		var we *WrongCodeError
		if !errors.As(err, &we) || we.Left != MaxTries-i || !errors.Is(err, ErrWrongCode) {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if _, err := o.Open(f, wrongCode(code)); !errors.Is(err, ErrTooManyTries) {
		t.Fatalf("last try: %v", err)
	}
	// Spent: even the right code is refused for this file in this session.
	if _, err := o.Open(f, strings.Join(code, " ")); !errors.Is(err, ErrTooManyTries) {
		t.Fatalf("right code after the tries: %v", err)
	}
	// A new session (a new Opener) can try again.
	var fresh Opener
	if _, err := fresh.Open(f, strings.Join(code, " ")); err != nil {
		t.Fatal(err)
	}
}

func TestSealedTriesAtOnce(t *testing.T) {
	cheap(t)
	f, code := sealTest(t)
	var o Opener
	var wg sync.WaitGroup
	var mu sync.Mutex
	wrong := 0
	for range MaxTries + 3 {
		wg.Go(func() {
			_, err := o.Open(f, wrongCode(code))
			if errors.Is(err, ErrWrongCode) {
				mu.Lock()
				wrong++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if wrong > MaxTries-1 {
		t.Fatalf("%d codes were tried, more than %d", wrong, MaxTries-1)
	}
}

func TestSealedTypoIsNotATry(t *testing.T) {
	cheap(t)
	f, code := sealTest(t)
	var o Opener
	for range MaxTries + 2 {
		_, err := o.Open(f, "notaword "+strings.Join(code[1:], " "))
		var uw *UnknownWordError
		if !errors.As(err, &uw) || uw.Word != "notaword" {
			t.Fatalf("typo: %v", err)
		}
		if _, err := o.Open(f, strings.Join(code[:5], " ")); !errors.Is(err, ErrCodeLength) {
			t.Fatalf("five words: %v", err)
		}
	}
	if _, err := o.Open(f, strings.Join(code, " ")); err != nil {
		t.Fatalf("typos used up the tries: %v", err)
	}
}

// edit changes one field of the file's JSON.
func edit(t *testing.T, f []byte, change func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(f, &m); err != nil {
		t.Fatal(err)
	}
	change(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSealedWeakParams(t *testing.T) {
	f, code := sealWith(t, DefaultParams)
	right := strings.Join(code, " ")
	kdfOf := func(m map[string]any) map[string]any { return m["kdf"].(map[string]any) }
	for name, change := range map[string]func(m map[string]any){
		"weaker passes": func(m map[string]any) { kdfOf(m)["time"] = 2 },
		"less memory":   func(m map[string]any) { kdfOf(m)["memory"] = 32 << 10 },
		"no lanes":      func(m map[string]any) { kdfOf(m)["threads"] = 0 },
		"huge memory":   func(m map[string]any) { kdfOf(m)["memory"] = 4 << 20 },
		"many passes":   func(m map[string]any) { kdfOf(m)["time"] = 1000 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := edit(t, f, change)
			if _, err := Peek(bad); !errors.Is(err, ErrWeakParams) {
				t.Fatalf("Peek: %v", err)
			}
			var o Opener
			if _, err := o.Open(bad, right); !errors.Is(err, ErrWeakParams) {
				t.Fatalf("Open: %v", err)
			}
		})
	}
}

func TestSealedTampered(t *testing.T) {
	cheap(t)
	f, code := sealTest(t)
	right := strings.Join(code, " ")
	kdfOf := func(m map[string]any) map[string]any { return m["kdf"].(map[string]any) }
	cases := []struct {
		name   string
		change func(m map[string]any)
		want   error
	}{
		{"other passes in bounds", func(m map[string]any) { kdfOf(m)["time"] = 2 }, ErrWrongCode},
		{"other fingerprint", func(m map[string]any) { m["fingerprint"] = "SHA256:evil" }, ErrWrongCode},
		{"other salt", func(m map[string]any) { kdfOf(m)["salt"] = "AAAAAAAAAAAAAAAAAAAAAA==" }, ErrWrongCode},
		{"other kdf", func(m map[string]any) { kdfOf(m)["name"] = "argon2d" }, ErrNotSealed},
		{"other version", func(m map[string]any) { m["version"] = 2 }, ErrNotSealed},
		{"other format", func(m map[string]any) { m["format"] = "something" }, ErrNotSealed},
		{"short nonce", func(m map[string]any) { m["nonce"] = "AAAA" }, ErrNotSealed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var o Opener
			if _, err := o.Open(edit(t, f, c.change), right); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	t.Run("flipped ciphertext", func(t *testing.T) {
		var m map[string]any
		_ = json.Unmarshal(f, &m)
		s := []byte(m["sealed"].(string))
		if s[10] == 'A' {
			s[10] = 'B'
		} else {
			s[10] = 'A'
		}
		bad := edit(t, f, func(m map[string]any) { m["sealed"] = string(s) })
		var o Opener
		if _, err := o.Open(bad, right); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("not a sealed file", func(t *testing.T) {
		var o Opener
		for _, b := range [][]byte{[]byte(testKey), []byte("{}"), nil, f[:len(f)/2], bytes.Repeat([]byte(" "), MaxSealed+1)} {
			if _, err := o.Open(b, right); !errors.Is(err, ErrNotSealed) {
				t.Fatalf("%.20q: %v", b, err)
			}
		}
	})
}

func TestSealRefusesWeakParams(t *testing.T) {
	code, _ := NewCode()
	if _, err := Seal("k", []byte(testKey), "fp", code, Params{Time: 1, Memory: 64 << 10, Threads: 4}); !errors.Is(err, ErrWeakParams) {
		t.Fatalf("got %v", err)
	}
	if _, err := Seal("k", []byte(testKey), "fp", code[:3], DefaultParams); !errors.Is(err, ErrCodeLength) {
		t.Fatalf("got %v", err)
	}
}

func TestNewCodeWords(t *testing.T) {
	_, index := words()
	seen := map[string]bool{}
	for range 50 {
		code, err := NewCode()
		if err != nil || len(code) != CodeWords {
			t.Fatal(code, err)
		}
		for _, w := range code {
			if _, ok := index[w]; !ok {
				t.Fatalf("%q not in the list", w)
			}
			seen[w] = true
		}
	}
	if len(seen) < 200 {
		t.Fatalf("only %d distinct words in 300 draws", len(seen))
	}
}

func TestWriteFreeNeverOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Downloads")
	a, err := WriteFree(dir, "id_phone", []byte("one"))
	if err != nil || filepath.Base(a) != "id_phone.davishkey" {
		t.Fatal(a, err)
	}
	b, err := WriteFree(dir, "id_phone", []byte("two"))
	if err != nil || filepath.Base(b) != "id_phone-2.davishkey" {
		t.Fatal(b, err)
	}
	if got, _ := os.ReadFile(a); string(got) != "one" { //nolint:gosec // a test temp dir
		t.Fatalf("first file is %q", got)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(b); st.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", st.Mode())
		}
	}
}

func TestProblemNames(t *testing.T) {
	for want, err := range map[string]error{
		"wrong-code":   &WrongCodeError{Left: 2},
		"unknown-word": &UnknownWordError{Word: "x"},
		"length":       ErrCodeLength,
		"too-many":     ErrTooManyTries,
		"weak":         ErrWeakParams,
		"not-sealed":   ErrNotSealed,
		"":             errors.New("other"),
	} {
		if got, _, _ := Problem(err); got != want {
			t.Fatalf("%v: %q", err, got)
		}
	}
}

func TestForgetOnlyItsOwnFile(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "Downloads")
	p, err := WriteFree(dir, "id_phone", []byte("sealed"))
	if err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "photo.jpg")
	other := filepath.Join(base, "id_phone.davishkey")
	for _, f := range []string{keep, other} {
		if err := os.WriteFile(f, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{keep, other, filepath.Join(dir, "missing.davishkey"), dir} {
		if Forget(dir, bad) == nil {
			t.Fatalf("removed %s", bad)
		}
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link.davishkey")
		if err := os.Symlink(other, link); err != nil {
			t.Fatal(err)
		}
		if Forget(dir, link) == nil {
			t.Fatal("removed through a link")
		}
	}
	if err := Forget(dir, p); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{keep, other} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("%s is gone", f)
		}
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("the sealed file is still there: %v", err)
	}
}
