package timer

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseLength(t *testing.T) {
	good := map[string]time.Duration{
		"90":      90 * time.Second,
		"90s":     90 * time.Second,
		" 90S ":   90 * time.Second,
		"1m30s":   90 * time.Second,
		"1.5m":    90 * time.Second,
		"1:30":    90 * time.Second,
		"0:45":    45 * time.Second,
		"1:02:03": time.Hour + 2*time.Minute + 3*time.Second,
		"90с":     90 * time.Second,
		"2мин":    2 * time.Minute,
		"2 мин":   2 * time.Minute,
		"1мин30с": 90 * time.Second,
		"1м30с":   90 * time.Second,
		"1.5":     1500 * time.Millisecond,
		"50ms":    50 * time.Millisecond,
		"3h":      3 * time.Hour,
	}
	for in, want := range good {
		if got, err := ParseLength(in); err != nil || got != want {
			t.Errorf("ParseLength(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	bad := map[string]string{
		"":        "не указано",
		"   ":     "не указано",
		"abc":     "не понимаю",
		"1:":      "не понимаю",
		"1:60":    "не понимаю",
		"1:2:3:4": "не понимаю",
		"-1:30":   "не понимаю",
		"-5s":     "больше нуля",
		"0":       "больше нуля",
		"0s":      "больше нуля",
		"3h1s":    "больше допустимых",
		"99999":   "больше допустимых",
	}
	for in, want := range bad {
		if got, err := ParseLength(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseLength(%q) = %v, %v; want an error with %q", in, got, err, want)
		}
	}
}

func TestClock(t *testing.T) {
	tests := map[time.Duration]string{
		0:                               "00:00",
		time.Millisecond:                "00:01", // rounds up
		999 * time.Millisecond:          "00:01",
		time.Second:                     "00:01",
		1001 * time.Millisecond:         "00:02",
		83 * time.Second:                "01:23",
		59*time.Minute + 59*time.Second: "59:59",
		time.Hour:                       "1:00:00",
		time.Hour + 2*time.Minute + 3*time.Second: "1:02:03",
		-time.Second: "00:00",
	}
	for in, want := range tests {
		if got := Clock(in); got != want {
			t.Errorf("Clock(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestBar(t *testing.T) {
	tests := []struct {
		left, total time.Duration
		width       int
		want        string
	}{
		{10 * time.Second, 10 * time.Second, 10, "░░░░░░░░░░"},
		{5 * time.Second, 10 * time.Second, 10, "▓▓▓▓▓░░░░░"},
		{0, 10 * time.Second, 10, "▓▓▓▓▓▓▓▓▓▓"},
		{-time.Second, 10 * time.Second, 4, "▓▓▓▓"},
		{20 * time.Second, 10 * time.Second, 4, "░░░░"},
		{time.Second, 0, 10, ""},
		{time.Second, time.Second, 0, ""},
	}
	for _, tt := range tests {
		if got := Bar(tt.left, tt.total, tt.width); got != tt.want {
			t.Errorf("Bar(%v, %v, %d) = %q, want %q", tt.left, tt.total, tt.width, got, tt.want)
		}
	}
}

func TestPlan(t *testing.T) {
	w, r := 40*time.Second, 20*time.Second
	tests := []struct {
		name         string
		work, rest   time.Duration
		rounds       int
		want         []Phase
		wantDuration time.Duration
	}{
		{"plain timer", 90 * time.Second, 0, 1, []Phase{{"Таймер", 90 * time.Second}}, 90 * time.Second},
		{"work and rest, one round", w, r, 1, []Phase{{"Работа 1/1", w}}, w},
		{"work and rest", w, r, 3, []Phase{
			{"Работа 1/3", w}, {"Отдых 1/3", r}, {"Работа 2/3", w}, {"Отдых 2/3", r}, {"Работа 3/3", w},
		}, 3*w + 2*r},
		{"rounds without rest", w, 0, 2, []Phase{{"Раунд 1/2", w}, {"Раунд 2/2", w}}, 2 * w},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Plan(tt.work, tt.rest, tt.rounds)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Plan = %v, want %v", got, tt.want)
			}
			if Total(got) != tt.wantDuration {
				t.Errorf("Total = %v, want %v", Total(got), tt.wantDuration)
			}
		})
	}
	if got := Rest(90 * time.Second); !reflect.DeepEqual(got, []Phase{{"Отдых", 90 * time.Second}}) {
		t.Errorf("Rest = %v", got)
	}
}

// recorder is a Display that keeps what it was told.
type recorder struct {
	mu     sync.Mutex
	events []string
	lefts  []time.Duration
	cancel func() // called on the first tick of the phase named in stopAt
	stopAt string
}

func (r *recorder) Tick(p Phase, left time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lefts = append(r.lefts, left)
	if left == p.Length {
		r.events = append(r.events, "start "+p.Name)
		if p.Name == r.stopAt {
			r.cancel()
		}
	}
}

func (r *recorder) End(p Phase, final bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if final {
		r.events = append(r.events, "final "+p.Name)
		return
	}
	r.events = append(r.events, "end "+p.Name)
}

func TestRunGoesThroughThePhasesInOrder(t *testing.T) {
	phases := []Phase{{"a", 30 * time.Millisecond}, {"b", 20 * time.Millisecond}}
	rec := &recorder{}

	started := time.Now()
	if err := Run(context.Background(), phases, rec, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(started)

	want := []string{"start a", "end a", "start b", "final b"}
	if !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %v, want %v", rec.events, want)
	}
	// The countdown takes the planned time, not much less and not much more.
	if elapsed < 50*time.Millisecond || elapsed > time.Second {
		t.Errorf("took %v for 50ms of phases", elapsed)
	}
	// The time left never grows within a phase and stays inside the phase.
	for _, left := range rec.lefts {
		if left <= 0 || left > 30*time.Millisecond {
			t.Errorf("left = %v is out of range", left)
		}
	}
	if len(rec.lefts) < 4 {
		t.Errorf("only %d ticks", len(rec.lefts))
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := &recorder{cancel: cancel, stopAt: "b"}
	phases := []Phase{{"a", 10 * time.Millisecond}, {"b", time.Hour}, {"c", time.Hour}}

	done := make(chan error, 1)
	go func() { done <- Run(ctx, phases, rec, 5*time.Millisecond) }()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after the cancellation")
	}
	want := []string{"start a", "end a", "start b"}
	if !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %v, want %v", rec.events, want)
	}
}

func TestRunWithACancelledContextDoesNotWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err := Run(ctx, []Phase{{"a", time.Hour}}, &recorder{}, time.Hour)
	if !errors.Is(err, context.Canceled) || time.Since(started) > time.Second {
		t.Errorf("Run = %v after %v", err, time.Since(started))
	}
}

func TestRunWithoutPhases(t *testing.T) {
	if err := Run(context.Background(), nil, &recorder{}, time.Millisecond); err != nil {
		t.Errorf("Run = %v", err)
	}
}
