package workout

import (
	"strings"
	"testing"
)

func TestCleanNote(t *testing.T) {
	long := strings.Repeat("я", MaxNoteRunes)
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"   ", ""},
		{"тяжело, плохо спал", "тяжело, плохо спал"},
		{"  тяжело,\n\tплохо   спал \r\n", "тяжело, плохо спал"},
		{long, long}, // the limit counts characters, not bytes
	}
	for _, tt := range tests {
		got, err := CleanNote(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("CleanNote(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}

	_, err := CleanNote(long + "я")
	if err == nil || !strings.Contains(err.Error(), "201") {
		t.Errorf("a note over the limit: %v", err)
	}
}
