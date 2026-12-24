// Package workout holds the domain model of trainlog and the parser for
// the short notation the user types: "махи 16 5x20".
package workout

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Set is one set of an exercise. Exactly one of Reps and Duration is set:
// swings are counted in reps, a plank is held for a duration.
type Set struct {
	Reps     int
	Duration time.Duration
}

// Timed reports whether the set is measured in time rather than reps.
func (s Set) Timed() bool { return s.Duration > 0 }

// Entry is a single exercise with all its sets, as recorded in one command.
type Entry struct {
	Exercise string
	Weight   Weight // zero means bodyweight
	Sets     []Set
	// Note is an optional remark about the entry: "тяжело, плохо спал".
	Note string
	// Light marks a recovery workout. It keeps the streak going but is not
	// counted as load when deciding whether a day off is due.
	Light bool
}

// Timed reports whether the entry is measured in time. The parser
// guarantees that all sets of an entry are of the same kind.
func (e Entry) Timed() bool {
	return len(e.Sets) > 0 && e.Sets[0].Timed()
}

// TotalReps returns the number of repetitions across all sets.
func (e Entry) TotalReps() int {
	var n int
	for _, s := range e.Sets {
		n += s.Reps
	}
	return n
}

// TotalDuration returns the time under load across all sets.
func (e Entry) TotalDuration() time.Duration {
	var d time.Duration
	for _, s := range e.Sets {
		d += s.Duration
	}
	return d
}

// Volume is the total load moved: weight × reps. It is zero for
// bodyweight and timed exercises.
func (e Entry) Volume() Weight {
	return e.Weight * Weight(e.TotalReps())
}

// FormatSets renders the sets compactly: "5×20" when all sets are equal,
// "20+18+15" or "30 с + 45 с" otherwise.
func (e Entry) FormatSets() string {
	sep := "+"
	if e.Timed() {
		sep = " + "
	}
	return formatSets(e.Sets, "×", sep, formatAmountHuman)
}

// Notation renders the entry in the input notation, so that
// Parse(strings.Fields(e.Notation())) returns an equal entry.
func (e Entry) Notation() string {
	parts := []string{e.Exercise}
	if e.Weight > 0 {
		parts = append(parts, e.Weight.Format(","))
	}
	parts = append(parts, e.SetsNotation())
	return strings.Join(parts, " ")
}

// SetsNotation renders the sets in the input notation: "5x20", "30s+45s".
func (e Entry) SetsNotation() string {
	return formatSets(e.Sets, "x", "+", formatAmountNotation)
}

func formatSets(sets []Set, times, sep string, amount func(Set) string) string {
	if len(sets) == 0 {
		return ""
	}
	if len(sets) > 1 && allEqual(sets) {
		return strconv.Itoa(len(sets)) + times + amount(sets[0])
	}
	parts := make([]string, len(sets))
	for i, s := range sets {
		parts[i] = amount(s)
	}
	return strings.Join(parts, sep)
}

func allEqual(sets []Set) bool {
	for _, s := range sets[1:] {
		if s != sets[0] {
			return false
		}
	}
	return true
}

func formatAmountHuman(s Set) string {
	if s.Timed() {
		return FormatDuration(s.Duration)
	}
	return strconv.Itoa(s.Reps)
}

func formatAmountNotation(s Set) string {
	if s.Timed() {
		return strconv.Itoa(int(s.Duration/time.Second)) + "s"
	}
	return strconv.Itoa(s.Reps)
}

// FormatDuration renders a duration as "45 с", "2 мин" or "1 мин 30 с".
func FormatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d/time.Hour), int(d%time.Hour/time.Minute), int(d%time.Minute/time.Second)

	var parts []string
	if h > 0 {
		parts = append(parts, strconv.Itoa(h)+" ч")
	}
	if m > 0 {
		parts = append(parts, strconv.Itoa(m)+" мин")
	}
	if s > 0 || len(parts) == 0 {
		parts = append(parts, strconv.Itoa(s)+" с")
	}
	return strings.Join(parts, " ")
}

// ExerciseKey normalizes an exercise name for matching, so that
// "Гоблет  Присед" and "гоблет присёд" refer to the same exercise.
func ExerciseKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(normalizeSpace(name)), "ё", "е")
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
