package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/timer"
)

// quick makes a harness whose timer redraws every few milliseconds.
func quick(t *testing.T) *cli {
	t.Helper()
	t.Parallel()
	c := newCLI(t)
	c.app.tick = 5 * time.Millisecond
	return c
}

func TestTimerPlain(t *testing.T) {
	c := quick(t)
	// Into a buffer the countdown prints a line per phase, not a redrawn one.
	if got := c.ok("timer", "1s"); got != "Таймер: 1 с\nГотово.\n" {
		t.Errorf("timer 1s:\n%q", got)
	}
}

func TestTimerRounds(t *testing.T) {
	c := quick(t)
	// 500 ms rounds to "1 с" and the plan lasts 1.5 s, which rounds to 2.
	want := "Таймер: 2 раунда по 1 с, отдых 1 с, всего 2 с\n" +
		"Работа 1/2: 1 с\n" +
		"Отдых 1/2: 1 с\n" +
		"Работа 2/2: 1 с\n" +
		"Готово.\n"
	if got := c.ok("timer", "500ms", "--rest", "500ms", "--rounds", "2"); got != want {
		t.Errorf("timer with rounds:\n%s\nwant:\n%s", got, want)
	}
}

func TestTimerStopsOnInterrupt(t *testing.T) {
	c := quick(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	var out, errOut bytes.Buffer
	started := time.Now()
	code := run(ctx, c.app, []string{"timer", "1h"}, strings.NewReader(""), &out, &errOut)
	if code != 0 || errOut.Len() != 0 {
		t.Errorf("code = %d, stderr = %q; stopping the timer is not an error", code, errOut.String())
	}
	if out.String() != "Таймер: 1 ч\nТаймер остановлен.\n" {
		t.Errorf("output = %q", out.String())
	}
	if time.Since(started) > 5*time.Second {
		t.Errorf("the timer took %v to stop", time.Since(started))
	}
}

func TestTimerArguments(t *testing.T) {
	c := quick(t)
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"timer"}, "укажите время"},
		{[]string{"timer", "1", "2"}, "укажите время"},
		{[]string{"timer", "abc"}, "не понимаю время"},
		{[]string{"timer", "0"}, "больше нуля"},
		{[]string{"timer", "4h"}, "больше допустимых"},
		{[]string{"timer", "10s", "--rest", "abc"}, "--rest: не понимаю время"},
		{[]string{"timer", "10s", "--rounds", "0"}, "--rounds"},
		{[]string{"timer", "10s", "--rounds", "101"}, "--rounds"},
		{[]string{"timer", "3h", "--rest", "1s", "--rounds", "5"}, "весь таймер длится"},
	} {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want %q", tt.args, got, tt.want)
		}
	}
}

func TestAddWithRest(t *testing.T) {
	c := quick(t)

	want := "Записано: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг\nОтдых: 1 с\nГотово.\n"
	if got := c.ok("add", "махи", "16", "5x20", "--rest", "500ms"); got != want {
		t.Errorf("add --rest:\n%q\nwant:\n%q", got, want)
	}
	if got := c.ok("today"); !strings.Contains(got, "махи") {
		t.Errorf("the entry was not recorded:\n%s", got)
	}

	// A bad rest is refused before anything is recorded.
	if got := c.fail("add", "планка", "3x60s", "--rest", "abc"); !strings.Contains(got, "--rest: не понимаю время") {
		t.Errorf("bad rest: %q", got)
	}
	if got := c.ok("today"); strings.Contains(got, "планка") {
		t.Errorf("an entry with a bad --rest was recorded:\n%s", got)
	}
}

func TestAddWithRestInterrupted(t *testing.T) {
	c := quick(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Interrupt as soon as the rest has started: a fixed delay is flaky on slow machines.
	out := &cancelOnWrite{marker: "Отдых: 1 ч", cancel: cancel}
	var errOut bytes.Buffer
	code := run(ctx, c.app, []string{"add", "махи", "16", "5x20", "--rest", "1h"}, strings.NewReader(""), out, &errOut)
	if code != 0 || !strings.HasSuffix(out.String(), "Отдых: 1 ч\nТаймер остановлен.\n") {
		t.Errorf("code = %d, output = %q, stderr = %q", code, out.String(), errOut.String())
	}
	// Stopping the rest does not undo the entry.
	if got := c.ok("today"); !strings.Contains(got, "махи") {
		t.Errorf("the entry is gone:\n%s", got)
	}
}

// cancelOnWrite collects what is written and calls cancel once the marker has been seen.
type cancelOnWrite struct {
	bytes.Buffer
	marker string
	cancel func()
}

func (w *cancelOnWrite) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if strings.Contains(w.String(), w.marker) {
		w.cancel()
	}
	return n, err
}

func TestTermDisplayRedrawsInPlace(t *testing.T) {
	var buf bytes.Buffer
	d := &termDisplay{w: &buf, tty: true}
	p := timer.Phase{Name: "Отдых", Length: 10 * time.Second}

	d.Tick(p, 10*time.Second)
	d.Tick(p, 9*time.Second)
	want := "\rОтдых          00:10  ░░░░░░░░░░░░░░░░░░░░" +
		"\rОтдых          00:09  ▓▓░░░░░░░░░░░░░░░░░░"
	if buf.String() != want {
		t.Errorf("ticks:\n%q\nwant:\n%q", buf.String(), want)
	}

	// The last line is longer than the line of "готово": the leftover is blanked.
	buf.Reset()
	d.End(p, false)
	line := strings.TrimSuffix(buf.String(), "\n")
	if !strings.HasPrefix(line, "\rОтдых          готово ") || strings.Count(line, "\r") != 1 {
		t.Errorf("end: %q", buf.String())
	}
	if !strings.HasSuffix(buf.String(), "\n") || strings.Contains(buf.String(), "\a") {
		t.Errorf("end must finish the line and be silent without sound: %q", buf.String())
	}
	if d.drawn != 0 {
		t.Errorf("drawn = %d after End", d.drawn)
	}
}

func TestTermDisplayBeeps(t *testing.T) {
	p := timer.Phase{Name: "Отдых", Length: time.Second}

	var buf bytes.Buffer
	d := &termDisplay{w: &buf, tty: true, sound: true}
	d.End(p, false)
	if n := strings.Count(buf.String(), "\a"); n != 1 {
		t.Errorf("%d beeps at the end of a phase, want 1", n)
	}

	buf.Reset()
	d.End(p, true)
	if n := strings.Count(buf.String(), "\a"); n != 3 {
		t.Errorf("%d beeps at the end of the timer, want 3", n)
	}

	// A file or a pipe gets no control characters at all.
	buf.Reset()
	plain := &termDisplay{w: &buf, sound: true}
	plain.Tick(p, time.Second)
	plain.End(p, true)
	if strings.ContainsAny(buf.String(), "\a\r") {
		t.Errorf("control characters in a plain output: %q", buf.String())
	}
}

func TestTermDisplayAbort(t *testing.T) {
	var buf bytes.Buffer
	d := &termDisplay{w: &buf, tty: true}
	d.abort() // nothing drawn yet: nothing to finish
	if buf.Len() != 0 {
		t.Errorf("abort wrote %q before any drawing", buf.String())
	}
	d.Tick(timer.Phase{Name: "Отдых", Length: time.Minute}, time.Minute)
	buf.Reset()
	d.abort()
	if buf.String() != "\n" {
		t.Errorf("abort = %q, want a line break", buf.String())
	}
}

func TestIsTerminal(t *testing.T) {
	if isTerminal(&bytes.Buffer{}) {
		t.Error("a buffer is not a terminal")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Error("a file is not a terminal")
	}
}
