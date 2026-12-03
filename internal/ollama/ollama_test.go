package ollama

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// code is the apperr code of err, "" when it has none.
func code(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestCheckModel(t *testing.T) {
	for _, ok := range []string{
		"llama3.2:3b",
		"hf.co/bartowski/Llama-3.2-1B-Instruct-GGUF:Q4_K_M",
		"qwen2.5-coder:7b",
		strings.Repeat("a", 255),
	} {
		if err := CheckModel(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", " llama", "llama 3", "llama;rm -rf /", "-x", "a'b", "a\nb",
		strings.Repeat("a", 256),
	} {
		if code(CheckModel(bad)) != apperr.InvalidInput {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCurlLines(t *testing.T) {
	d, err := DeleteLine("127.0.0.1", 11435, "llama3.2:3b")
	if err != nil {
		t.Fatal(err)
	}
	if want := `curl -X DELETE http://127.0.0.1:11435/api/delete -d '{"model":"llama3.2:3b"}'`; d != want {
		t.Fatalf("delete line\n got %s\nwant %s", d, want)
	}
	p, err := PullLine("127.0.0.1", 11435, "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	if want := `curl http://127.0.0.1:11435/api/pull -d '{"model":"gemma3:12b"}'`; p != want {
		t.Fatalf("pull line\n got %s\nwant %s", p, want)
	}
	if _, err := DeleteLine("evil.example", 11434, "x"); code(err) != apperr.InvalidInput {
		t.Fatal("host not checked")
	}
	if _, err := PullLine("127.0.0.1", 0, "x"); code(err) != apperr.InvalidInput {
		t.Fatal("port not checked")
	}
	if _, err := PullLine("127.0.0.1", 11434, "a b"); code(err) != apperr.InvalidInput {
		t.Fatal("model not checked")
	}
}

func TestCurlLineIPv6(t *testing.T) {
	d, err := DeleteLine("::1", 11434, "x")
	if err != nil {
		t.Fatal(err)
	}
	if want := `curl -X DELETE 'http://[::1]:11434/api/delete' -d '{"model":"x"}'`; d != want {
		t.Fatalf("got %s", d)
	}
}
