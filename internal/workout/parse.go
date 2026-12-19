package workout

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Upper bounds catch typos ("5x200" instead of "5x20"), not ambitions.
const (
	maxSets     = 50
	maxReps     = 1000
	maxDuration = 2 * time.Hour
)

// ParseError describes the part of the input that could not be understood.
type ParseError struct {
	Token  string // empty when the input as a whole is malformed
	Reason string
}

func (e *ParseError) Error() string {
	if e.Token == "" {
		return e.Reason
	}
	return fmt.Sprintf("%q: %s", e.Token, e.Reason)
}

const setsHint = "пишите 5x20, 20 или 20+18+15, для времени 3x60s"

// Parse reads an entry from command-line arguments:
//
//	махи 16 5x20          5 sets of 20 reps with 16 kg
//	гоблет присед 16 4x12 multi-word exercise names are fine
//	отжимания 20+18+15    uneven sets, bodyweight
//	планка 3x60s          timed sets
//
// The last token is always the sets. The token before it is the weight
// when it starts with a digit; everything else is the exercise name.
// Arguments may themselves contain spaces, as when the user quotes a name.
func Parse(args []string) (Entry, error) {
	tokens := strings.Fields(strings.Join(args, " "))
	if len(tokens) < 2 {
		return Entry{}, &ParseError{Reason: "нужны упражнение и подходы, например: махи 16 5x20"}
	}

	sets, err := parseSets(tokens[len(tokens)-1])
	if err != nil {
		return Entry{}, err
	}
	name := tokens[:len(tokens)-1]

	var weight Weight
	if len(name) > 1 && startsWithDigit(name[len(name)-1]) {
		if weight, err = parseWeight(name[len(name)-1]); err != nil {
			return Entry{}, err
		}
		name = name[:len(name)-1]
	}

	exercise := strings.Join(name, " ")
	if !hasLetter(exercise) {
		return Entry{}, &ParseError{Token: exercise, Reason: "в названии упражнения должны быть буквы"}
	}

	return Entry{Exercise: exercise, Weight: weight, Sets: sets}, nil
}

// ParseLine is Parse for a single string, split on whitespace.
func ParseLine(line string) (Entry, error) {
	return Parse(strings.Fields(line))
}

func parseWeight(token string) (Weight, error) {
	w, ok := parseKilograms(token)
	switch {
	case !ok:
		return 0, &ParseError{Token: token, Reason: "не понимаю вес, пример: 16, 16кг или 16,5"}
	case w == 0:
		return 0, &ParseError{Token: token, Reason: "вес должен быть больше нуля; без веса просто не указывайте его"}
	case w > maxWeight:
		return 0, &ParseError{Token: token, Reason: fmt.Sprintf("вес больше %v, похоже на опечатку", maxWeight)}
	}
	return w, nil
}

var timesSign = strings.NewReplacer("×", "x", "х", "x", "*", "x")

func parseSets(token string) ([]Set, error) {
	s := timesSign.Replace(strings.ToLower(token))

	if countStr, amountStr, ok := strings.Cut(s, "x"); ok {
		count, err := strconv.Atoi(countStr)
		if err != nil {
			return nil, &ParseError{Token: token, Reason: "не понимаю число подходов, " + setsHint}
		}
		if count < 1 || count > maxSets {
			return nil, &ParseError{Token: token, Reason: fmt.Sprintf("число подходов должно быть от 1 до %d", maxSets)}
		}
		set, err := parseAmount(amountStr, token)
		if err != nil {
			return nil, err
		}
		sets := make([]Set, count)
		for i := range sets {
			sets[i] = set
		}
		return sets, nil
	}

	parts := strings.Split(strings.ReplaceAll(s, "/", "+"), "+")
	if len(parts) > maxSets {
		return nil, &ParseError{Token: token, Reason: fmt.Sprintf("больше %d подходов, похоже на опечатку", maxSets)}
	}
	sets := make([]Set, len(parts))
	for i, p := range parts {
		set, err := parseAmount(p, token)
		if err != nil {
			return nil, err
		}
		if i > 0 && set.Timed() != sets[0].Timed() {
			return nil, &ParseError{Token: token, Reason: "в одной записи нельзя смешивать повторы и время"}
		}
		sets[i] = set
	}
	return sets, nil
}

// Cyrillic units are mapped to the ones time.ParseDuration understands.
// Longer units go first: NewReplacer tries pairs in argument order.
var durationUnits = strings.NewReplacer(
	"мин", "m", "min", "m", "м", "m",
	"сек", "s", "sec", "s", "с", "s",
	"ч", "h",
)

// parseAmount reads the size of one set: reps ("20") or time ("60s",
// "1m30s", "90с"). token is the whole sets token, used in error messages.
func parseAmount(s, token string) (Set, error) {
	if s == "" {
		return Set{}, &ParseError{Token: token, Reason: "не хватает числа, " + setsHint}
	}

	if isDigits(s) {
		reps, err := strconv.Atoi(s)
		if err != nil || reps < 1 || reps > maxReps {
			return Set{}, &ParseError{Token: token, Reason: fmt.Sprintf("повторов должно быть от 1 до %d", maxReps)}
		}
		return Set{Reps: reps}, nil
	}

	d, err := time.ParseDuration(durationUnits.Replace(s))
	if err != nil || !startsWithDigit(s) {
		return Set{}, &ParseError{Token: token, Reason: "не понимаю подходы, " + setsHint}
	}
	if d < time.Second || d > maxDuration || d%time.Second != 0 {
		return Set{}, &ParseError{
			Token:  token,
			Reason: "время подхода: целое число секунд, от 1 с до " + FormatDuration(maxDuration),
		}
	}
	return Set{Duration: d}, nil
}

func startsWithDigit(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}
