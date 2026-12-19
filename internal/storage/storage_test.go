package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

var fixedNow = time.Date(2026, 12, 19, 8, 30, 0, 0, time.UTC)

func openTest(t *testing.T) *Store {
	t.Helper()
	// A non-ASCII directory reproduces Windows profiles like C:\Users\Макс.
	path := filepath.Join(t.TempDir(), "тренировки", "trainlog.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	s.now = func() time.Time { return fixedNow }
	return s
}

func mustParse(t *testing.T, line string) workout.Entry {
	t.Helper()
	e, err := workout.ParseLine(line)
	if err != nil {
		t.Fatalf("ParseLine(%q): %v", line, err)
	}
	return e
}

func date(y int, m time.Month, d int) workout.Date { return workout.Date{Year: y, Month: m, Day: d} }

func TestMigrationsAreNumberedConsecutively(t *testing.T) {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no migrations embedded")
	}
	for i, f := range files {
		want := fmt.Sprintf("migrations/%04d_", i+1)
		if len(f) < len(want) || f[:len(want)] != want {
			t.Errorf("migration %d is %s, want prefix %s", i+1, f, want)
		}
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "a", "b", "trainlog.db")

	for range 2 {
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		var version int
		if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		files, _ := fs.Glob(migrations, "migrations/*.sql")
		if version != len(files) {
			t.Errorf("user_version = %d, want %d", version, len(files))
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenRejectsNewerSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trainlog.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	if _, err := Open(ctx, path); err == nil {
		t.Fatal("Open succeeded on a database from a newer version")
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	s := openTest(t)
	_, err := s.db.ExecContext(context.Background(),
		"INSERT INTO sets (entry_id, position, reps, duration_s) VALUES (42, 0, 10, 0)")
	if err == nil {
		t.Fatal("inserted a set for a missing entry; foreign_keys pragma is off")
	}
}

func TestAddAndList(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	inputs := []string{"махи 16 5x20", "отжимания 20+18+15", "планка 3x60s", "вис 16,5 30s+45s"}
	var want []Record
	for _, in := range inputs {
		e := mustParse(t, in)
		got, err := s.Add(ctx, day, e)
		if err != nil {
			t.Fatalf("Add(%q): %v", in, err)
		}
		if got.ID == 0 || got.Date != day || !got.LoggedAt.Equal(fixedNow) {
			t.Errorf("Add(%q) returned %+v", in, got)
		}
		want = append(want, Record{ID: got.ID, LoggedAt: fixedNow, Dated: workout.Dated{Date: day, Entry: e}})
	}

	got, err := s.Entries(ctx, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Entries:\n got  %+v\n want %+v", got, want)
	}
}

func TestExerciseNameIsCanonical(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	if _, err := s.Add(ctx, day, mustParse(t, "Гоблет присед 16 4x12")); err != nil {
		t.Fatal(err)
	}
	rec, err := s.Add(ctx, day, mustParse(t, "гоблет   присёд 16 3x10"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Exercise != "Гоблет присед" {
		t.Errorf("Exercise = %q, want the first spelling %q", rec.Exercise, "Гоблет присед")
	}

	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM exercises").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("exercises = %d, want 1", n)
	}
}

func TestEntriesFiltersByDate(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	days := []workout.Date{date(2026, 12, 17), date(2026, 12, 18), date(2026, 12, 19), date(2026, 12, 20)}
	// Added out of order: results must still come sorted by day.
	for _, i := range []int{2, 0, 3, 1} {
		if _, err := s.Add(ctx, days[i], mustParse(t, fmt.Sprintf("махи 16 %d", 10+i))); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Entries(ctx, days[1], days[2])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2", len(got))
	}
	for i, r := range got {
		if r.Date != days[i+1] || r.TotalReps() != 11+i {
			t.Errorf("entry %d: date %v, reps %d", i, r.Date, r.TotalReps())
		}
	}

	empty, err := s.Entries(ctx, date(2027, 1, 1), date(2027, 1, 31))
	if err != nil || len(empty) != 0 {
		t.Errorf("empty range: %v, %v", empty, err)
	}
}

func TestAddRejectsEntryWithoutSets(t *testing.T) {
	s := openTest(t)
	if _, err := s.Add(context.Background(), date(2026, 12, 19), workout.Entry{Exercise: "махи"}); err == nil {
		t.Fatal("Add accepted an entry without sets")
	}
}

func TestCanceledContext(t *testing.T) {
	s := openTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.Add(ctx, date(2026, 12, 19), mustParse(t, "махи 16 5x20")); err == nil {
		t.Error("Add succeeded with a canceled context")
	}
	if _, err := s.Entries(ctx, date(2026, 12, 19), date(2026, 12, 19)); err == nil {
		t.Error("Entries succeeded with a canceled context")
	}
}

func TestDeleteLast(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	first, err := s.Add(ctx, day, mustParse(t, "махи 16 5x20"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Add(ctx, day.AddDays(-1), mustParse(t, "планка 30s+45s"))
	if err != nil {
		t.Fatal(err)
	}

	// The last added entry goes first, even though it belongs to an earlier day.
	for _, want := range []Record{second, first} {
		got, err := s.DeleteLast(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("DeleteLast:\n got  %+v\n want %+v", got, want)
		}
	}

	if _, err := s.DeleteLast(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteLast on empty store: %v, want ErrNotFound", err)
	}

	var sets int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sets").Scan(&sets); err != nil {
		t.Fatal(err)
	}
	if sets != 0 {
		t.Errorf("%d orphaned sets left", sets)
	}
}

func TestDeleteLastRemovesUnusedExercise(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	for _, line := range []string{"махи 16 10", "махи 16 12", "мхаи 16 5x20"} {
		if _, err := s.Add(ctx, day, mustParse(t, line)); err != nil {
			t.Fatal(err)
		}
	}

	exercises := func() []string {
		t.Helper()
		rows, err := s.db.QueryContext(ctx, "SELECT name FROM exercises ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var names []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			names = append(names, n)
		}
		return names
	}

	if _, err := s.DeleteLast(ctx); err != nil {
		t.Fatal(err)
	}
	if got := exercises(); !reflect.DeepEqual(got, []string{"махи"}) {
		t.Errorf("after undoing the typo: %v, want [махи]", got)
	}

	if _, err := s.DeleteLast(ctx); err != nil {
		t.Fatal(err)
	}
	if got := exercises(); !reflect.DeepEqual(got, []string{"махи"}) {
		t.Errorf("exercise with remaining entries was removed: %v", got)
	}
}

func mustParseDate(t *testing.T, s string) workout.Date {
	t.Helper()
	d, err := workout.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
