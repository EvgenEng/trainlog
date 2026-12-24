package workout

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// GoalKind says what a weekly goal counts.
type GoalKind string

// The kinds of goals. Reps, volume and time are goals for one exercise;
// days is the number of training days in a week, whatever they were spent on.
const (
	GoalReps   GoalKind = "reps"
	GoalVolume GoalKind = "volume"
	GoalTime   GoalKind = "time"
	GoalDays   GoalKind = "days"
)

// Goal is something to reach in every week.
type Goal struct {
	// Exercise is empty for GoalDays.
	Exercise string
	Kind     GoalKind
	// Target is in repetitions, grams, seconds or days, depending on Kind.
	Target int64
}

// Limits catch typos, like the limits of the parser do.
const (
	maxGoalReps     = 100_000
	maxGoalVolume   = 1_000_000 * Kilogram
	maxGoalDuration = 100 * time.Hour
	// MaxGoalDays is the most days a week can have.
	MaxGoalDays = 7
)

const goalHint = "пишите 1000 (повторы), 2000кг (объём) или 10мин, 90s (время)"

// ParseGoalTarget reads the size of a goal for an exercise: "1000" is
// repetitions, "2000кг" is volume and "10мин" or "90s" is time. A plain 0
// means "no goal" and comes back as zero reps.
func ParseGoalTarget(token string) (GoalKind, int64, error) {
	s := strings.ToLower(token)

	if isDigits(s) {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n > maxGoalReps {
			return "", 0, &ParseError{Token: token, Reason: fmt.Sprintf("повторов в неделю не больше %d", maxGoalReps)}
		}
		return GoalReps, n, nil
	}

	for _, suffix := range weightSuffixes {
		if strings.HasSuffix(s, suffix) {
			w, ok := parseKilograms(s)
			switch {
			case !ok:
				return "", 0, &ParseError{Token: token, Reason: "не понимаю объём, " + goalHint}
			case w == 0 || w > maxGoalVolume:
				return "", 0, &ParseError{Token: token, Reason: fmt.Sprintf("объём в неделю от 1 г до %v", maxGoalVolume)}
			}
			return GoalVolume, int64(w), nil
		}
	}

	d, err := time.ParseDuration(durationUnits.Replace(s))
	if err != nil || !startsWithDigit(s) {
		return "", 0, &ParseError{Token: token, Reason: "не понимаю цель, " + goalHint}
	}
	if d < time.Second || d > maxGoalDuration || d%time.Second != 0 {
		return "", 0, &ParseError{
			Token:  token,
			Reason: "время в неделю: целое число секунд, от 1 с до " + FormatDuration(maxGoalDuration),
		}
	}
	return GoalTime, int64(d / time.Second), nil
}
