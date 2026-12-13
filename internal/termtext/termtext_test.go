package termtext

import (
	"strings"
	"testing"
)

func TestFit(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		align Alignment
		want  string
	}{
		{"東京", 7, Center, " 東京  "},
		{"東京", 6, Right, "  東京"},
		{"東京", 3, Left, "東…"},
		{"東京", 2, Left, "… "},
		{"e\u0301cole", 3, Left, "e\u0301c…"},
		{"\U0001f1ef\U0001f1f5xy", 3, Left, "\U0001f1ef\U0001f1f5…"},
		{"too long", 1, Left, "…"},
		{"empty", 0, Left, ""},
	} {
		if got := Fit(tc.text, tc.width, tc.align); got != tc.want {
			t.Errorf("Fit(%q, %d, %d) = %q, want %q", tc.text, tc.width, tc.align, got, tc.want)
		}
	}
}

func TestWrapSpacesAndClusters(t *testing.T) {
	const text = "東 e\u0301 東京"
	if got := strings.Join(Fold(text, 4), "|"); got != "東 |e\u0301 |東京" {
		t.Errorf("banner lost a space or cluster: %q", got)
	}
	if line, rest := CutLine(text, 4, false); line != "東 e\u0301" || rest != "東京" {
		t.Errorf("word at right edge: %q / %q", line, rest)
	}
	if line, rest := CutLine("東京   港", 4, false); line != "東京" || rest != "港" {
		t.Errorf("word separator: %q / %q", line, rest)
	}
	if line, rest := CutLine("東京  \u0301港", 4, false); line != "東京" || rest != " \u0301港" {
		t.Errorf("split combining mark from its base: %q / %q", line, rest)
	}
	if line, rest := CutLine("東京", 1, false); line != "東" || rest != "京" {
		t.Errorf("narrow field did not advance a whole cluster: %q / %q", line, rest)
	}
}
