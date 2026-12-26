package auth

import (
	"crypto/rand"
	_ "embed"
	"fmt"
	"math/big"
	"strings"
)

// WordList is the EFF large word list without its four hyphenated words,
// one word per line. It is CC BY 4.0, https://www.eff.org/copyright.
//
//go:embed words.txt
var WordList string

// WordCount gives 77 bits, too many to guess even for a tunnel provider that
// records the sign-in and attacks it offline.
const WordCount = 6

var knownWords = strings.Fields(WordList)

func randomWords(count int) (string, error) {
	picked := make([]string, count)
	for i := range picked {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(knownWords))))
		if err != nil {
			return "", err
		}
		picked[i] = knownWords[n.Int64()]
	}
	return strings.Join(picked, "-"), nil
}

func randomPIN() (string, error) { return randomDigits(6) }

func randomDigits(count int) (string, error) {
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(count)), nil)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", count, n), nil
}

// randomDevice names a device so that people can tell it apart, such as
// amber-falcon-4821. It is not a secret and gives no access.
func randomDevice() (string, error) {
	words, err := randomWords(2)
	if err != nil {
		return "", err
	}
	digits, err := randomDigits(4)
	return words + "-" + digits, err
}

// ParseWords accepts any case and any separators, and names a mistyped word.
func ParseWords(typed string) (string, error) {
	words := strings.FieldsFunc(strings.ToLower(typed), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, word := range words {
		if !isKnown(word) {
			return "", fmt.Errorf("%q is not a word that shares use, check its spelling", word)
		}
	}
	if len(words) != WordCount {
		return "", fmt.Errorf("enter all %d words, got %d", WordCount, len(words))
	}
	return strings.Join(words, "-"), nil
}

func isKnown(word string) bool {
	for _, known := range knownWords {
		if known == word {
			return true
		}
	}
	return false
}
