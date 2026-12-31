package keyfile

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"unicode"
)

// The EFF large word list (https://www.eff.org/dice, July 2016, CC BY 3.0
// US, by the Electronic Frontier Foundation), its words only, one a line,
// in its order. 7776 words: each carries log2(7776) ≈ 12.9 bits.
//
//go:embed eff_large_words.txt
var effWords string

// CodeWords is how many words a sealed key file's code has (≈ 77 bits).
const CodeWords = 6

var (
	wordsOnce sync.Once
	wordList  []string
	wordIndex map[string]struct{}
)

func words() ([]string, map[string]struct{}) {
	wordsOnce.Do(func() {
		wordList = strings.Fields(effWords)
		wordIndex = make(map[string]struct{}, len(wordList))
		for _, w := range wordList {
			wordIndex[w] = struct{}{}
		}
	})
	return wordList, wordIndex
}

// NewCode draws CodeWords words, each uniformly from the list.
func NewCode() ([]string, error) {
	list, _ := words()
	out := make([]string, CodeWords)
	n := big.NewInt(int64(len(list)))
	for i := range out {
		v, err := rand.Int(rand.Reader, n)
		if err != nil {
			return nil, fmt.Errorf("keyfile: random word: %w", err)
		}
		out[i] = list[v.Int64()]
	}
	return out, nil
}

// ErrCodeLength means the code typed does not have CodeWords words.
var ErrCodeLength = errors.New("keyfile: the code has six words")

// UnknownWordError names a typed word that is not in the list: a typo,
// caught before the slow key derivation.
type UnknownWordError struct{ Word string }

func (e *UnknownWordError) Error() string { return "keyfile: not a code word: " + e.Word }

// ParseCode reads a typed code: any case, words split by spaces, commas or
// line breaks. Hyphens stay, as some words have one (t-shirt, yo-yo).
func ParseCode(s string) ([]string, error) {
	_, index := words()
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '.' || r == ';'
	})
	if len(f) != CodeWords {
		return nil, ErrCodeLength
	}
	for _, w := range f {
		if _, ok := index[w]; !ok {
			return nil, &UnknownWordError{Word: w}
		}
	}
	return f, nil
}
