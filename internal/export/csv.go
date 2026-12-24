// Package export writes the diary in formats other programs can read.
package export

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Dialect selects how a CSV file is laid out.
type Dialect int

const (
	// Excel targets Excel with a Russian locale: UTF-8 with a byte order mark
	// (without it Excel misreads Cyrillic), ";" between fields, decimal comma,
	// CRLF line endings and Russian headers.
	Excel Dialect = iota
	// Standard follows RFC 4180 with "," between fields, decimal point and
	// English headers, for scripts and other tools.
	Standard
)

// Options controls the CSV output.
type Options struct {
	Dialect Dialect
	// PerSet writes one row per set instead of one row per entry.
	PerSet bool
}

type column struct {
	excel, standard string
}

var (
	entryColumns = []column{
		{"Дата", "date"},
		{"Упражнение", "exercise"},
		{"Вес, кг", "weight_kg"},
		{"Подходы", "sets"},
		{"Число подходов", "set_count"},
		{"Повторы", "reps"},
		{"Время, с", "duration_s"},
		{"Объём, кг", "volume_kg"},
		{"Заметка", "note"},
		{"Лёгкая", "light"},
	}
	setColumns = []column{
		{"Дата", "date"},
		{"Упражнение", "exercise"},
		{"Вес, кг", "weight_kg"},
		{"Подход", "set"},
		{"Повторы", "reps"},
		{"Время, с", "duration_s"},
	}
)

// WriteCSV writes items as CSV. It returns the number of data rows written.
func WriteCSV(w io.Writer, items []workout.Dated, opts Options) (int, error) {
	excel := opts.Dialect == Excel
	if excel {
		if _, err := io.WriteString(w, "\uFEFF"); err != nil {
			return 0, err
		}
	}

	cw := csv.NewWriter(w)
	if excel {
		cw.Comma = ';'
		cw.UseCRLF = true
	}

	columns := entryColumns
	if opts.PerSet {
		columns = setColumns
	}
	header := make([]string, len(columns))
	for i, c := range columns {
		header[i] = c.standard
		if excel {
			header[i] = c.excel
		}
	}
	if err := cw.Write(header); err != nil {
		return 0, err
	}

	f := formatter{excel: excel}
	rows := 0
	for _, it := range items {
		var records [][]string
		if opts.PerSet {
			records = f.setRows(it)
		} else {
			records = [][]string{f.entryRow(it)}
		}
		for _, r := range records {
			if err := cw.Write(r); err != nil {
				return rows, err
			}
			rows++
		}
	}

	cw.Flush()
	return rows, cw.Error()
}

type formatter struct {
	excel bool
}

func (f formatter) entryRow(it workout.Dated) []string {
	e := it.Entry
	reps, duration := "", ""
	if e.Timed() {
		duration = seconds(e.TotalDuration())
	} else {
		reps = strconv.Itoa(e.TotalReps())
	}
	return []string{
		it.Date.String(),
		f.text(e.Exercise),
		f.weight(e.Weight),
		e.SetsNotation(),
		strconv.Itoa(len(e.Sets)),
		reps,
		duration,
		f.weight(e.Volume()),
		f.text(e.Note),
		f.flag(e.Light),
	}
}

func (f formatter) setRows(it workout.Dated) [][]string {
	e := it.Entry
	rows := make([][]string, len(e.Sets))
	for i, s := range e.Sets {
		reps, duration := "", ""
		if s.Timed() {
			duration = seconds(s.Duration)
		} else {
			reps = strconv.Itoa(s.Reps)
		}
		rows[i] = []string{
			it.Date.String(),
			f.text(e.Exercise),
			f.weight(e.Weight),
			strconv.Itoa(i + 1),
			reps,
			duration,
		}
	}
	return rows
}

// weight renders kilograms, or nothing for zero (bodyweight, no volume).
func (f formatter) weight(w workout.Weight) string {
	if w == 0 {
		return ""
	}
	if f.excel {
		return w.Format(",")
	}
	return w.Format(".")
}

// text guards free-form text against CSV injection: Excel evaluates a cell
// that starts with =, +, - or @ as a formula. A leading apostrophe makes it
// plain text, and Excel hides the apostrophe.
func (f formatter) text(s string) string {
	if f.excel && s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func seconds(d time.Duration) string {
	return strconv.FormatInt(int64(d/time.Second), 10)
}

// flag renders a yes/no column: "да" or an empty cell for Excel, which keeps
// the common case quiet, and "true" or "false" for scripts.
func (f formatter) flag(b bool) string {
	switch {
	case f.excel && b:
		return "да"
	case f.excel:
		return ""
	case b:
		return "true"
	default:
		return "false"
	}
}
