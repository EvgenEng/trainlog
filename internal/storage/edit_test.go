package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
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
