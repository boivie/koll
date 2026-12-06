package slug

import (
	"strings"
	"testing"
)

func TestMake(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Måla huset", "mala-huset"},
		{"Paint the house", "paint-the-house"},
		{"  Internet is down!  ", "internet-is-down"},
		{"Smörgåsbord & Ölkällare", "smorgasbord-olkallare"},
		{"Ærø Øst — straße", "aero-ost-strasse"},
		{"Crème brûlée, naïve café", "creme-brulee-naive-cafe"},
		{"Łódź", "lodz"},
		{"v2.0 release", "v2-0-release"},
		{"already-kebab-case", "already-kebab-case"},
		{"multiple   spaces\tand\nlines", "multiple-spaces-and-lines"},
		{"!!!", ""},
		{"日本語", ""},
		{"", ""},
		// 48 is reached inside "word": cut at the word boundary before it.
		{"one two three four five six seven eight ninth word", "one-two-three-four-five-six-seven-eight-ninth"},
		// The cut falls exactly on a hyphen.
		{strings.Repeat("a", 48) + " b", strings.Repeat("a", 48)},
		// One word longer than the limit is cut where it must be.
		{strings.Repeat("x", 60), strings.Repeat("x", 48)},
	} {
		got := Make(c.in)
		if got != c.want {
			t.Errorf("Make(%q) = %q, want %q", c.in, got, c.want)
		}
		if got != "" && !Valid(got) {
			t.Errorf("Make(%q) = %q is not a valid slug", c.in, got)
		}
	}
}

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		"house":                 true,
		"paint-the-house-2":     true,
		"a":                     true,
		strings.Repeat("a", 48): true,
		strings.Repeat("a", 49): false,
		"":                      false,
		"House":                 false,
		"-house":                false,
		"house-":                false,
		"paint--house":          false,
		"måla":                  false,
		"paint_house":           false,
		"paint house":           false,
		"house/paint-the-house": false,
	} {
		if Valid(s) != want {
			t.Errorf("Valid(%q) = %v, want %v", s, !want, want)
		}
	}
}

func TestUnique(t *testing.T) {
	long := strings.Repeat("word-", 9) + "end" // 48 bytes
	for _, c := range []struct {
		base, fallback string
		taken          []string
		want           string
	}{
		{"house", "board", nil, "house"},
		{"house", "board", []string{"house"}, "house-2"},
		{"house", "board", []string{"house", "house-2", "house-3"}, "house-4"},
		{"", "board", nil, "board"},
		{"", "board", []string{"board"}, "board-2"},
		// The suffix needs room: the base loses its last word.
		{long, "x", []string{long}, strings.TrimSuffix(long, "-end") + "-2"},
		{strings.Repeat("x", 48), "x", []string{strings.Repeat("x", 48)}, strings.Repeat("x", 46) + "-2"},
	} {
		used := map[string]bool{}
		for _, s := range c.taken {
			used[s] = true
		}
		got, err := Unique(c.base, c.fallback, func(s string) (bool, error) { return used[s], nil })
		if err != nil || got != c.want {
			t.Errorf("Unique(%q, %v) = %q, %v; want %q", c.base, c.taken, got, err, c.want)
		}
		if len(got) > MaxLen || !Valid(got) {
			t.Errorf("Unique(%q) = %q is not a valid slug", c.base, got)
		}
	}
}
