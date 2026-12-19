package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/EvgenEng/trainlog/internal/buildinfo"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	want := buildinfo.Get()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "full", args: []string{"version"}, want: want.String() + "\n"},
		{name: "short", args: []string{"version", "--short"}, want: want.Version + "\n"},
		{name: "root flag", args: []string{"--version"}, want: "trainlog " + want.Version + "\n"},
		{name: "root shorthand", args: []string{"-v"}, want: "trainlog " + want.Version + "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != 0 {
				t.Fatalf("exit code = %d, stderr: %s", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout = %q, want %q", stdout, tt.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "weighted reps",
			args: []string{"check", "махи", "16", "5x20"},
			want: "Упражнение:  махи\n" +
				"Вес:         16 кг\n" +
				"Подходы:     5×20\n" +
				"Повторы:     100\n" +
				"Объём:       1600 кг\n",
		},
		{
			name: "bodyweight uneven sets",
			args: []string{"check", "отжимания", "20+18+15"},
			want: "Упражнение:  отжимания\n" +
				"Вес:         собственный\n" +
				"Подходы:     20+18+15\n" +
				"Повторы:     53\n",
		},
		{
			name: "timed",
			args: []string{"check", "планка", "30s+45s"},
			want: "Упражнение:  планка\n" +
				"Вес:         собственный\n" +
				"Подходы:     30 с + 45 с\n" +
				"Время:       1 мин 15 с\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != 0 {
				t.Fatalf("exit code = %d, stderr: %s", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("stdout:\n%s\nwant:\n%s", stdout, tt.want)
			}
		})
	}
}

func TestCheckRejectsBadInput(t *testing.T) {
	for _, args := range [][]string{
		{"check"},
		{"check", "махи"},
		{"check", "махи", "16", "5y20"},
	} {
		code, stdout, stderr := run(t, args...)
		if code != 1 || stdout != "" {
			t.Errorf("%v: exit code %d, stdout %q", args, code, stdout)
		}
		if !strings.HasPrefix(stderr, "trainlog: ") {
			t.Errorf("%v: stderr = %q", args, stderr)
		}
	}
}

func TestHelpIsLocalized(t *testing.T) {
	code, stdout, _ := run(t, "--help")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	for _, s := range []string{"Использование:", "Команды:", "version", "показать справку"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("help output lacks %q:\n%s", s, stdout)
		}
	}
	if strings.Contains(stdout, "completion") {
		t.Errorf("completion command should be hidden:\n%s", stdout)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "unknown command", args: []string{"nope"}},
		{name: "unexpected argument", args: []string{"version", "extra"}},
		{name: "unknown flag", args: []string{"version", "--nope"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "trainlog: ") || strings.Count(stderr, "\n") != 1 {
				t.Errorf("stderr = %q, want a single trainlog-prefixed line", stderr)
			}
		})
	}
}
