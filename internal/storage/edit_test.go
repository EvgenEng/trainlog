package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func TestGetAndDelete(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	first, _ := s.Add(ctx, day, mustParse(t, "махи 16 5x20"))
	second, _ := s.Add(ctx, day, mustParse(t, "мхаи 16 10"))
	third, _ := s.Add(ctx, day, mustParse(t, "планка 3x60s"))

	got, err := s.Get(ctx, second.ID)
	if err != nil || !reflect.DeepEqual(got, second) {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, second)
	}

	// Deleting from the middle leaves the neighbors alone and cleans up the
	// exercise that only the deleted entry used.
	deleted, err := s.Delete(ctx, second.ID)
	if err != nil || !reflect.DeepEqual(deleted, second) {
		t.Fatalf("Delete = %+v, %v", deleted, err)
	}
	left, _ := s.Entries(ctx, day, day)
	if len(left) != 2 || left[0].ID != first.ID || left[1].ID != third.ID {
		t.Errorf("entries after delete: %+v", left)
	}
	names, _ := s.ExerciseNames(ctx)
	if !reflect.DeepEqual(names, []string{"махи", "планка"}) {
		t.Errorf("exercises after delete: %v", names)
	}

	for _, id := range []int64{second.ID, 999} {
		if _, err := s.Get(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%d): %v, want ErrNotFound", id, err)
		}
		if _, err := s.Delete(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(%d): %v, want ErrNotFound", id, err)
		}
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	if _, err := s.Add(ctx, day, mustParse(t, "Махи 16 10")); err != nil {
		t.Fatal(err)
	}
	orig, err := s.Add(ctx, day, mustParse(t, "мхаи 16 5x20"))
	if err != nil {
		t.Fatal(err)
	}

	s.now = func() time.Time { return fixedNow.Add(time.Hour) }
	newDay := day.AddDays(-1)
	before, after, err := s.Update(ctx, orig.ID, newDay, mustParse(t, "махи 24 3x10"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, orig) {
		t.Errorf("before = %+v, want %+v", before, orig)
	}
	want := Record{ID: orig.ID, LoggedAt: orig.LoggedAt}
	want.Date = newDay
	want.Entry = mustParse(t, "Махи 24 3x10") // canonical name of the existing exercise
	if !reflect.DeepEqual(after, want) {
		t.Errorf("after = %+v, want %+v", after, want)
	}

	stored, err := s.Get(ctx, orig.ID)
	if err != nil || !reflect.DeepEqual(stored, after) {
		t.Errorf("stored = %+v, %v; want %+v", stored, err, after)
	}
	names, _ := s.ExerciseNames(ctx)
	if !reflect.DeepEqual(names, []string{"Махи"}) {
		t.Errorf("the misspelled exercise was not cleaned up: %v", names)
	}

	if _, _, err := s.Update(ctx, 999, day, mustParse(t, "махи 10")); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update of missing entry: %v", err)
	}
}

func TestBackup(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)
	for _, line := range []string{"махи 16 5x20", "планка 30s+45s"} {
		if _, err := s.Add(ctx, day, mustParse(t, line)); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(t.TempDir(), "копии", BackupName(fixedNow))
	if err := s.Backup(ctx, path); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "trainlog-2026-12-19-083000.db" {
		t.Errorf("BackupName = %s", filepath.Base(path))
	}

	copied, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	want, _ := s.AllEntries(ctx)
	got, err := copied.AllEntries(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("backup content:\n got  %+v\n want %+v", got, want)
	}

	if err := s.Backup(ctx, path); !errors.Is(err, os.ErrExist) {
		t.Errorf("second backup to the same path: %v, want os.ErrExist", err)
	}
}

func TestNotes(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := date(2026, 12, 19)

	e := mustParse(t, "махи 16 5x20")
	e.Note = "тяжело, плохо спал"
	added, err := s.Add(ctx, day, e)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := s.Add(ctx, day, mustParse(t, "планка 3x60s"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.Entries(ctx, day, day)
	if err != nil || len(got) != 2 || got[0].Note != e.Note || got[1].Note != "" {
		t.Fatalf("Entries = %+v, %v", got, err)
	}

	// Update replaces the note, and an empty one removes it.
	e.Note = "лучше"
	_, after, err := s.Update(ctx, added.ID, day, e)
	if err != nil || after.Note != "лучше" {
		t.Fatalf("Update = %+v, %v", after, err)
	}
	e.Note = ""
	if _, _, err := s.Update(ctx, added.ID, day, e); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Get(ctx, added.ID); err != nil || r.Note != "" {
		t.Errorf("Get after clearing = %+v, %v", r, err)
	}
	if r, err := s.Get(ctx, plain.ID); err != nil || r.Note != "" {
		t.Errorf("another entry changed: %+v, %v", r, err)
	}
}

// A diary made by trainlog v0.5 has no notes column. Opening it with the new
// version adds the column and keeps every entry.
func TestOpenUpgradesADatabaseWithoutNotes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trainlog.db")

	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	first, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		string(first),
		`INSERT INTO exercises (id, key, name, created_at) VALUES (1, 'махи', 'махи', '2026-12-01T10:00:00Z')`,
		`INSERT INTO entries (id, exercise_id, performed_on, logged_at, weight_g) VALUES (1, 1, '2026-12-01', '2026-12-01T10:00:00Z', 16000)`,
		`INSERT INTO sets (entry_id, position, reps, duration_s) VALUES (1, 0, 20, 0)`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	r, err := s.Get(ctx, 1)
	if err != nil || r.Exercise != "махи" || r.Note != "" || r.TotalReps() != 20 {
		t.Errorf("Get = %+v, %v", r, err)
	}
}

func TestDays(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	if days, err := s.Days(ctx); err != nil || len(days) != 0 {
		t.Fatalf("Days of an empty diary = %v, %v", days, err)
	}
	for _, in := range []struct {
		day  workout.Date
		line string
	}{
		{date(2026, 12, 19), "махи 16 5x20"},
		{date(2026, 12, 17), "планка 3x60s"},
		{date(2026, 12, 19), "отжимания 20"},
	} {
		if _, err := s.Add(ctx, in.day, mustParse(t, in.line)); err != nil {
			t.Fatal(err)
		}
	}
	want := []workout.Date{date(2026, 12, 17), date(2026, 12, 19)}
	if days, err := s.Days(ctx); err != nil || !reflect.DeepEqual(days, want) {
		t.Errorf("Days = %v, %v; want %v", days, err, want)
	}
}
