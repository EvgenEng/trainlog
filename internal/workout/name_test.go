package workout

import (
	"errors"
	"testing"
)

func TestCleanName(t *testing.T) {
	got, err := CleanName("  гоблет   присед ")
	if err != nil || got != "гоблет присед" {
		t.Errorf("CleanName = %q, %v", got, err)
	}

	for _, bad := range []string{"", "   ", "16", "16,5"} {
		var pe *ParseError
		if _, err := CleanName(bad); !errors.As(err, &pe) {
			t.Errorf("CleanName(%q) error = %v, want *ParseError", bad, err)
		}
	}
}

func TestEditDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"махи", "махи", 0},
		{"махи", "мхаи", 1},  // adjacent swap
		{"махи", "махт", 1},  // substitution
		{"махи", "мах", 1},   // deletion
		{"махи", "махии", 1}, // insertion
		{"махи", "", 4},
		{"отжимания", "отжиманя", 1},
		{"приседания", "присед", 4},
		{"ca", "abc", 3}, // OSA does not allow editing a swapped pair again
	}
	for _, tt := range tests {
		if got := editDistance([]rune(tt.a), []rune(tt.b)); got != tt.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := editDistance([]rune(tt.b), []rune(tt.a)); got != tt.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d (symmetry)", tt.b, tt.a, got, tt.want)
		}
	}
}

func TestClosest(t *testing.T) {
	names := []string{"махи", "отжимания", "гоблет присед", "планка"}

	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"мхаи", "махи", true},
		{"МАХТ", "махи", true},
		{"отжиманя", "отжимания", true},
		{"отжимния", "отжимания", true},
		{"гоблет присдд", "гоблет присед", true},
		{"махи", "", false}, // exact match is not a typo
		{"Махи", "", false}, // neither is a case difference
		{"жим", "", false},  // short name, nothing within one edit
		{"мельница", "", false},
		{"плнк", "", false}, // two edits away from a short name
	}
	for _, tt := range tests {
		got, ok := Closest(tt.in, names)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("Closest(%q) = %q, %t; want %q, %t", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}

	if _, ok := Closest("махи", nil); ok {
		t.Error("Closest with no candidates reported a match")
	}
}
