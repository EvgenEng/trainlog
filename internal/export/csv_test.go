package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func items(t *testing.T) []workout.Dated {
	t.Helper()
	day := workout.Date{Year: 2026, Month: time.December, Day: 19}
	var out []workout.Dated
	for _, line := range []string{"махи 16,5 2x20", "отжимания 20+18", "планка 30s+45s"} {
		e, err := workout.ParseLine(line)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, workout.Dated{Date: day, Entry: e})
	}
	return out
}

func TestWriteCSVExcel(t *testing.T) {
	var buf bytes.Buffer
	n, err := WriteCSV(&buf, items(t), Options{Dialect: Excel})
	if err != nil {
		t.Fatal(err)
	}
	want := "\uFEFF" +
		"Дата;Упражнение;Вес, кг;Подходы;Число подходов;Повторы;Время, с;Объём, кг;Заметка;Лёгкая\r\n" +
		"2026-12-19;махи;16,5;2x20;2;40;;660;;\r\n" +
		"2026-12-19;отжимания;;20+18;2;38;;;;\r\n" +
		"2026-12-19;планка;;30s+45s;2;;75;;;\r\n"
	if n != 3 || buf.String() != want {
		t.Errorf("rows = %d, output:\n%q\nwant:\n%q", n, buf.String(), want)
	}
}

func TestWriteCSVStandard(t *testing.T) {
	var buf bytes.Buffer
	if _, err := WriteCSV(&buf, items(t), Options{Dialect: Standard}); err != nil {
		t.Fatal(err)
	}
	want := "date,exercise,weight_kg,sets,set_count,reps,duration_s,volume_kg,note,light\n" +
		"2026-12-19,махи,16.5,2x20,2,40,,660,,false\n" +
		"2026-12-19,отжимания,,20+18,2,38,,,,false\n" +
		"2026-12-19,планка,,30s+45s,2,,75,,,false\n"
	if buf.String() != want {
		t.Errorf("output:\n%q\nwant:\n%q", buf.String(), want)
	}
}

func TestWriteCSVPerSet(t *testing.T) {
	var buf bytes.Buffer
	n, err := WriteCSV(&buf, items(t), Options{Dialect: Standard, PerSet: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "date,exercise,weight_kg,set,reps,duration_s\n" +
		"2026-12-19,махи,16.5,1,20,\n" +
		"2026-12-19,махи,16.5,2,20,\n" +
		"2026-12-19,отжимания,,1,20,\n" +
		"2026-12-19,отжимания,,2,18,\n" +
		"2026-12-19,планка,,1,,30\n" +
		"2026-12-19,планка,,2,,45\n"
	if n != 6 || buf.String() != want {
		t.Errorf("rows = %d, output:\n%s\nwant:\n%s", n, buf.String(), want)
	}
}

func TestWriteCSVEmpty(t *testing.T) {
	var buf bytes.Buffer
	n, err := WriteCSV(&buf, nil, Options{Dialect: Standard})
	if err != nil || n != 0 || strings.Count(buf.String(), "\n") != 1 {
		t.Errorf("empty export: %d rows, %v, %q", n, err, buf.String())
	}
}

// TestWriteCSVQuotingRoundTrip feeds awkward names through a real CSV reader
// to make sure separators and quotes inside a field survive.
func TestWriteCSVQuotingRoundTrip(t *testing.T) {
	names := []string{`жим; стоя`, `"турецкий" подъём`, "махи, двумя", "=HYPERLINK(1)", "-плиометрика", "@x"}
	var in []workout.Dated
	for _, n := range names {
		in = append(in, workout.Dated{Entry: workout.Entry{Exercise: n, Sets: []workout.Set{{Reps: 5}}}})
	}

	for _, d := range []Dialect{Excel, Standard} {
		var buf bytes.Buffer
		if _, err := WriteCSV(&buf, in, Options{Dialect: d}); err != nil {
			t.Fatal(err)
		}
		r := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\uFEFF")))
		if d == Excel {
			r.Comma = ';'
		}
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatalf("dialect %d: %v", d, err)
		}
		for i, n := range names {
			got, want := rows[i+1][1], n
			if d == Excel && strings.ContainsRune("=+-@", rune(n[0])) {
				want = "'" + n
			}
			if got != want {
				t.Errorf("dialect %d: name %q came back as %q, want %q", d, n, got, want)
			}
		}
	}
}

type failingWriter struct{ after int }

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.after <= 0 {
		return 0, errors.New("disk full")
	}
	w.after--
	return len(p), nil
}

func TestWriteCSVReportsWriteErrors(t *testing.T) {
	if _, err := WriteCSV(&failingWriter{}, items(t), Options{Dialect: Excel}); err == nil {
		t.Error("BOM write error was ignored")
	}
	if _, err := WriteCSV(&failingWriter{after: 1}, items(t), Options{Dialect: Excel}); err == nil {
		t.Error("data write error was ignored")
	}
}

func TestWriteCSVNote(t *testing.T) {
	day := workout.Date{Year: 2026, Month: time.December, Day: 19}
	e, err := workout.ParseLine("махи 16 5x20")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	for note, want := range map[string]string{
		"тяжело, плохо спал": `"тяжело, плохо спал"`, // a comma needs quoting in the standard dialect
		"=SUM(A1)":           "=SUM(A1)",
	} {
		buf.Reset()
		e.Note = note
		if _, err := WriteCSV(&buf, []workout.Dated{{Date: day, Entry: e}}, Options{Dialect: Standard}); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(buf.String(), ","+want+",false\n") {
			t.Errorf("note %q: %q does not end with the note cell %s", note, buf.String(), want)
		}
	}

	// In the Excel dialect a note that looks like a formula is made plain text.
	buf.Reset()
	e.Note = "=SUM(A1)"
	if _, err := WriteCSV(&buf, []workout.Dated{{Date: day, Entry: e}}, Options{Dialect: Excel}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(buf.String(), ";'=SUM(A1);\r\n") {
		t.Errorf("formula in a note was not neutralized: %q", buf.String())
	}
}

func TestWriteCSVLight(t *testing.T) {
	day := workout.Date{Year: 2026, Month: time.December, Day: 19}
	e, err := workout.ParseLine("растяжка 20м")
	if err != nil {
		t.Fatal(err)
	}
	e.Light = true
	for dialect, want := range map[Dialect]string{Excel: ";да\r\n", Standard: ",true\n"} {
		var buf bytes.Buffer
		if _, err := WriteCSV(&buf, []workout.Dated{{Date: day, Entry: e}}, Options{Dialect: dialect}); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(buf.String(), want) {
			t.Errorf("dialect %v: %q does not end with %q", dialect, buf.String(), want)
		}
	}
}
