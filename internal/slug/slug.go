// Package slug makes the kebab-case names boards, tasks, sections and steps
// are referenced by: folded to ASCII, at most MaxLen characters, and made
// unique with -2, -3, … on collision.
package slug

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// MaxLen is the longest a slug may be.
const MaxLen = 48

var valid = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Valid reports whether s is a well-formed slug: lowercase ASCII letters and
// digits in words joined by single hyphens, at most MaxLen long.
func Valid(s string) bool { return len(s) <= MaxLen && valid.MatchString(s) }

// letters spells the Latin letters that do not decompose into a base letter
// and an accent, so folding them by dropping marks would lose them.
var letters = map[rune]string{
	'ø': "o", 'Ø': "o", 'æ': "ae", 'Æ': "ae", 'œ': "oe", 'Œ': "oe",
	'ß': "ss", 'đ': "d", 'Đ': "d", 'ł': "l", 'Ł': "l", 'þ': "th", 'Þ': "th",
	'ð': "d", 'Ð': "d", 'ı': "i",
}

// Make turns a title into a slug: "Måla huset" is "mala-huset". Anything that
// is not an ASCII letter or digit after folding separates words. A title with
// none (only punctuation, or a script that does not fold to ASCII) makes "".
func Make(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range norm.NFD.String(title) {
		if unicode.Is(unicode.Mn, r) {
			continue // the accent of a decomposed letter
		}
		s, ok := letters[r]
		if !ok {
			r = unicode.ToLower(r)
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				s = string(r)
			}
		}
		if s == "" {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteString(s)
	}
	return trim(b.String(), MaxLen)
}

// Cut cuts a slug to at most n bytes, as Make cuts one to MaxLen: at a word
// boundary when the cut would fall inside a word.
func Cut(s string, n int) string { return trim(s, n) }

// trim cuts s to at most n bytes, at a word boundary when the cut would fall
// inside a word, so a long title does not end in half a word. A first word
// longer than n is cut where it must be.
func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if s[n] == '-' {
		return s[:n]
	}
	if i := strings.LastIndexByte(s[:n], '-'); i > 0 {
		return s[:i]
	}
	return s[:n]
}

// Unique answers base if it is free, else base-2, base-3, … , the first one
// taken does not report as used. base is cut to make room for the suffix, so
// the result is never longer than MaxLen. An empty base becomes fallback.
func Unique(base, fallback string, taken func(string) (bool, error)) (string, error) {
	if base == "" {
		base = fallback
	}
	for n := 1; ; n++ {
		s := base
		if n > 1 {
			suffix := "-" + strconv.Itoa(n)
			s = trim(base, MaxLen-len(suffix)) + suffix
		}
		used, err := taken(s)
		if err != nil {
			return "", err
		}
		if !used {
			return s, nil
		}
		if n > 100000 {
			return "", fmt.Errorf("slug: no free slug for %q", base)
		}
	}
}
