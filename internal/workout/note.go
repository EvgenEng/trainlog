package workout

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxNoteRunes is the longest note an entry can carry.
const MaxNoteRunes = 200

// CleanNote prepares the note of an entry: line breaks and runs of spaces
// become single spaces, so a note always fits on one line of a table and in
// one cell of a CSV file. An empty result means no note.
func CleanNote(s string) (string, error) {
	note := strings.Join(strings.Fields(s), " ")
	if n := utf8.RuneCountInString(note); n > MaxNoteRunes {
		return "", &ParseError{Reason: "заметка длиннее " + strconv.Itoa(MaxNoteRunes) + " символов (сейчас " + strconv.Itoa(n) + ")"}
	}
	return note, nil
}
