package workout

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func reps(n ...int) []Set {
	sets := make([]Set, len(n))
	for i, r := range n {
		sets[i] = Set{Reps: r}
	}
	return sets
}

func timed(d ...time.Duration) []Set {
	sets := make([]Set, len(d))
	for i, v := range d {
		sets[i] = Set{Duration: v}
	}
	return sets
}

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Entry
	}{
		{"махи 16 5x20", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20, 20, 20)}},
		{"махи 16кг 2x10", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(10, 10)}},
		{"махи 16KG 2x10", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(10, 10)}},
		{"жим 16,5 3x8", Entry{Exercise: "жим", Weight: 16500 * Gram, Sets: reps(8, 8, 8)}},
		{"жим 16.25 1x5", Entry{Exercise: "жим", Weight: 16250 * Gram, Sets: reps(5)}},
		{"гоблет присед 16 4x12", Entry{Exercise: "гоблет присед", Weight: 16 * Kilogram, Sets: reps(12, 12, 12, 12)}},
		{"  Гоблет   присед  16  4x12 ", Entry{Exercise: "Гоблет присед", Weight: 16 * Kilogram, Sets: reps(12, 12, 12, 12)}},
		{"отжимания 20+18+15", Entry{Exercise: "отжимания", Weight: 0, Sets: reps(20, 18, 15)}},
		{"отжимания 20/18/15", Entry{Exercise: "отжимания", Weight: 0, Sets: reps(20, 18, 15)}},
		{"подтягивания 8", Entry{Exercise: "подтягивания", Weight: 0, Sets: reps(8)}},
		{"махи 16 3х20", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20)}},
		{"махи 16 3Х20", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20)}},
		{"махи 16 3×20", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20)}},
		{"махи 16 3*20", Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20)}},
		{"планка 3x60s", Entry{Exercise: "планка", Weight: 0, Sets: timed(time.Minute, time.Minute, time.Minute)}},
		{"планка 2x45с", Entry{Exercise: "планка", Weight: 0, Sets: timed(45*time.Second, 45*time.Second)}},
		{"планка 90сек", Entry{Exercise: "планка", Weight: 0, Sets: timed(90 * time.Second)}},
		{"планка 1m30s", Entry{Exercise: "планка", Weight: 0, Sets: timed(90 * time.Second)}},
		{"планка 2мин", Entry{Exercise: "планка", Weight: 0, Sets: timed(2 * time.Minute)}},
		{"вис 16 30s+20s", Entry{Exercise: "вис", Weight: 16 * Kilogram, Sets: timed(30*time.Second, 20*time.Second)}},
		{"жим 2 гирь 16 5x5", Entry{Exercise: "жим 2 гирь", Weight: 16 * Kilogram, Sets: reps(5, 5, 5, 5, 5)}},
		{"burpees 10", Entry{Exercise: "burpees", Weight: 0, Sets: reps(10)}},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseLine(tt.in)
			if err != nil {
				t.Fatalf("ParseLine(%q) error: %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseLine(%q)\n got  %+v\n want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseQuotedArgs(t *testing.T) {
	got, err := Parse([]string{"гоблет присед", "16", "4x12"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Exercise != "гоблет присед" || got.Weight != 16*Kilogram {
		t.Errorf("got %+v", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		in        string
		wantToken string
		wantIn    string
	}{
		{"", "", "нужны упражнение и подходы"},
		{"махи", "", "нужны упражнение и подходы"},
		{"16 5x20", "16", "буквы"},
		{"махи 16 5y20", "5y20", "не понимаю подходы"},
		{"махи 16 x20", "x20", "не понимаю число подходов"},
		{"махи 16 5x", "5x", "не хватает числа"},
		{"махи 16 0x20", "0x20", "от 1 до 50"},
		{"махи 16 51x20", "51x20", "от 1 до 50"},
		{"махи 16 5x0", "5x0", "от 1 до 1000"},
		{"махи 16 5x1001", "5x1001", "от 1 до 1000"},
		{"махи 16 5x-3", "5x-3", "не понимаю подходы"},
		{"махи 16 20++15", "20++15", "не хватает числа"},
		{"махи 16 20+30s", "20+30s", "нельзя смешивать"},
		{"махи 16кгг 5x20", "16кгг", "не понимаю вес"},
		{"махи 16,55555 5x20", "16,55555", "не понимаю вес"},
		{"махи 16,5,5 5x20", "16,5,5", "не понимаю вес"},
		{"махи 0 5x20", "0", "больше нуля"},
		{"махи 501 5x20", "501", "похоже на опечатку"},
		{"махи 99999999999999999999 5x20", "99999999999999999999", "не понимаю вес"},
		{"планка 3x500ms", "3x500ms", "целое число секунд"},
		{"планка 3x1.5s", "3x1.5s", "целое число секунд"},
		{"планка 3x3h", "3x3h", "целое число секунд"},
		{"планка 3xs", "3xs", "не понимаю подходы"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			_, err := ParseLine(tt.in)
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("ParseLine(%q) error = %v, want *ParseError", tt.in, err)
			}
			if pe.Token != tt.wantToken {
				t.Errorf("Token = %q, want %q", pe.Token, tt.wantToken)
			}
			if !strings.Contains(pe.Reason, tt.wantIn) {
				t.Errorf("Reason = %q, want it to contain %q", pe.Reason, tt.wantIn)
			}
		})
	}
}

func TestParseErrorMessage(t *testing.T) {
	tests := []struct {
		err  *ParseError
		want string
	}{
		{&ParseError{Reason: "пусто"}, "пусто"},
		{&ParseError{Token: "5y20", Reason: "не понимаю"}, `"5y20": не понимаю`},
		{&ParseError{Token: "гиря", Reason: "x"}, `"гиря": x`},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("Error() = %q, want %q", got, tt.want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"махи 16 5x20", "отжимания 20+18+15", "планка 3x60s", "жим 16,5 3x8",
		"вис 16 30s+20s", "a 1", "махи 16 5x", "x 0x0", "планка 1m30s",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		e, err := ParseLine(in)
		if err != nil {
			return
		}

		if len(e.Sets) == 0 || len(e.Sets) > maxSets {
			t.Fatalf("%q: %d sets", in, len(e.Sets))
		}
		if e.Weight < 0 || e.Weight > maxWeight {
			t.Fatalf("%q: weight %d out of range", in, e.Weight)
		}
		for _, s := range e.Sets {
			if (s.Reps > 0) == s.Timed() || s.Timed() != e.Timed() {
				t.Fatalf("%q: inconsistent set %+v", in, s)
			}
		}

		again, err := ParseLine(e.Notation())
		if err != nil {
			t.Fatalf("%q: notation %q does not parse: %v", in, e.Notation(), err)
		}
		if !reflect.DeepEqual(again, e) {
			t.Fatalf("%q: round trip via %q\n got  %+v\n want %+v", in, e.Notation(), again, e)
		}
	})
}
