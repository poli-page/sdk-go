package main

import (
	"strconv"
	"strings"
	"testing"
)

// The description is written as `description: "<out>"` in YAML frontmatter.
// For the escapes escapeFrontmatter produces (\\ and \"), a YAML double-quoted
// scalar and a Go interpreted string literal read the same, so strconv.Unquote
// stands in for the YAML parse.
func TestEscapeFrontmatter(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string // what the frontmatter value reads back as
	}{
		{"colon and space (Documents.Proof)", "Proof returns the proof: a sha256.", "Proof returns the proof: a sha256."},
		{"double quote", `say "hi" now`, `say "hi" now`},
		{"backslash", `a\b`, `a\b`},
		{"backslash before quote", `a\"b`, `a\"b`},
		{"newline becomes a space", "one\ntwo", "one two"},
		{"cut at 150 runes", strings.Repeat("a", 200), strings.Repeat("a", 150)},
		{"multibyte rune across the 150 boundary", strings.Repeat("a", 149) + "éé", strings.Repeat("a", 149) + "é"},
		{"quote right at the cut is kept whole", strings.Repeat("a", 149) + `"b`, strings.Repeat("a", 149) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := escapeFrontmatter(tt.in)
			got, err := strconv.Unquote(`"` + out + `"`)
			if err != nil {
				t.Fatalf("description: %q is not a valid quoted scalar: %v", out, err)
			}
			if got != tt.want {
				t.Errorf("read back %q, want %q", got, tt.want)
			}
		})
	}
}
