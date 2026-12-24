// Package timer counts down rest and work intervals.
package timer

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MaxLength is the longest interval the timer accepts.
const MaxLength = 3 * time.Hour

// MaxRounds is the largest number of rounds.
const MaxRounds = 100

// Phase is one stretch of the countdown: "Работа 2/5" for 40 seconds.
type Phase struct {
	Name   string
	Length time.Duration
}

// Display shows the countdown. Run calls Tick when a phase starts and then
// once per interval with the time left, and End when the phase has run out.
// final is true for the last phase of the plan.
type Display interface {
	Tick(p Phase, left time.Duration)
	End(p Phase, final bool)
}

// Run counts the phases down one after another. It measures time against a
// deadline rather than by counting ticks, so a slow tick or a sleeping
// computer cannot make a phase longer than it should be. It returns the
// error of ctx if the countdown is canceled, and nil when every phase ran out.
func Run(ctx context.Context, phases []Phase, d Display, interval time.Duration) error {
	for i, p := range phases {
		if err := runPhase(ctx, p, d, interval); err != nil {
			return err
		}
		d.End(p, i == len(phases)-1)
	}
	return nil
}

func runPhase(ctx context.Context, p Phase, d Display, interval time.Duration) error {
	deadline := time.Now().Add(p.Length)
	d.Tick(p, p.Length)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			left := time.Until(deadline)
			if left <= 0 {
				return nil
			}
			d.Tick(p, left)
		}
	}
}

// Rest is a single phase called "Отдых".
func Rest(length time.Duration) []Phase {
	return []Phase{{Name: "Отдых", Length: length}}
}

// Plan lays out rounds of work with rest between them. There is no rest
// after the last round, since the training is over by then. Without rest and
// with one round it is a plain timer.
func Plan(work, rest time.Duration, rounds int) []Phase {
	if rounds == 1 && rest == 0 {
		return []Phase{{Name: "Таймер", Length: work}}
	}

	var phases []Phase
	for i := 1; i <= rounds; i++ {
		round := fmt.Sprintf("%d/%d", i, rounds)
		if rest == 0 {
			phases = append(phases, Phase{Name: "Раунд " + round, Length: work})
			continue
		}
		phases = append(phases, Phase{Name: "Работа " + round, Length: work})
		if i < rounds {
			phases = append(phases, Phase{Name: "Отдых " + round, Length: rest})
		}
	}
	return phases
}

// Total is the length of all the phases together.
func Total(phases []Phase) time.Duration {
	var total time.Duration
	for _, p := range phases {
		total += p.Length
	}
	return total
}

// ParseLength reads an interval the way people write it: "90" (seconds),
// "90s", "1m30s", "1.5m", "1:30" (minutes and seconds), "1:02:03", and the
// Russian "90с", "2мин", "1мин30с". The result is between a millisecond and
// MaxLength.
func ParseLength(s string) (time.Duration, error) {
	text := strings.ToLower(strings.TrimSpace(s))
	if text == "" {
		return 0, errors.New("не указано время")
	}

	d, err := parseLength(text)
	if err != nil {
		return 0, fmt.Errorf("не понимаю время %q: примеры 90, 90s, 1m30s, 1:30, 2мин", s)
	}
	switch {
	case d <= 0:
		return 0, fmt.Errorf("время %q должно быть больше нуля", s)
	case d > MaxLength:
		return 0, fmt.Errorf("время %q больше допустимых %s", s, MaxLength)
	}
	return d, nil
}

func parseLength(text string) (time.Duration, error) {
	if strings.Contains(text, ":") {
		return parseClock(text)
	}
	if n, err := strconv.ParseFloat(text, 64); err == nil {
		return time.Duration(n * float64(time.Second)), nil
	}
	text = strings.NewReplacer(" ", "", "мин", "m", "м", "m", "сек", "s", "с", "s", "ч", "h").Replace(text)
	return time.ParseDuration(text)
}

// parseClock reads "m:ss" and "h:mm:ss".
func parseClock(text string) (time.Duration, error) {
	parts := strings.Split(text, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, errors.New("bad clock")
	}
	var total time.Duration
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || (i > 0 && n > 59) {
			return 0, errors.New("bad clock")
		}
		total = total*60 + time.Duration(n)
	}
	return total * time.Second, nil
}

// Clock renders the time left as "01:23", or "1:02:03" over an hour. It
// rounds up, so the display shows 00:01 until the very end instead of 00:00.
func Clock(left time.Duration) string {
	secs := int((left + time.Second - 1) / time.Second)
	secs = max(secs, 0)
	h, m, s := secs/3600, secs%3600/60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// Bar draws how much of total has passed as a row of width cells.
func Bar(left, total time.Duration, width int) string {
	if total <= 0 || width <= 0 {
		return ""
	}
	done := int(float64(total-left) / float64(total) * float64(width))
	done = min(max(done, 0), width)
	return strings.Repeat("▓", done) + strings.Repeat("░", width-done)
}
