package task

import (
	"strings"
	"testing"
)

func TestMaskTaskTitleTextLengths(t *testing.T) {
	cases := map[string]string{
		"  ":       "",
		"春":        "春***春",
		"春日":       "春***日",
		"春天好":      "春***好",
		" 🐰中间文案🌸 ": "🐰***🌸",
		"春日" + strings.Repeat("好", 120) + "出发": "春***发",
	}
	for original, expected := range cases {
		if actual := MaskTaskTitle(original); actual != expected {
			t.Errorf("preview = %q, want %q", actual, expected)
		}
	}
}

func TestMaskTaskTitle(t *testing.T) {
	for input, want := range map[string]string{
		"":                      "",
		" 春 ":                   "春***春",
		"春日":                    "春***日",
		"春日出发去见你":               "春***你",
		"A":                     "A***A",
		"Go":                    "G***o",
		"  (Live Tour 2026!)  ": "L***r",
		"夏日Live":                "夏***e",
		"618活动2026":             "6***6",
		"2026":                  "2***6",
	} {
		if got := MaskTaskTitle(input); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}
