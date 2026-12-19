package storage

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func seed(t *testing.T, s *Store, entries map[string][]string) {
	t.Helper()
	for day, lines := range entries {
		d := mustParseDate(t, day)
		for _, line := range lines {
			if _, err := s.Add(context.Background(), d, mustParse(t, line)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestExercises(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	if list, err := s.Exercises(ctx); err != nil || len(list) != 0 {
		t.Fatalf("empty store: %v, %v", list, err)
	}

	seed(t, s, map[string][]string{
		"2026-12-10": {"махи 16 5x20", "планка 60s"},
		"2026-12-12": {"махи 16 3x20", "махи 16 20"},
		"2026-12-19": {"отжимания 20"},
	})

	got, err := s.Exercises(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Exercise{
		{Name: "отжимания", Entries: 1, Days: 1, First: date(2026, 12, 19), Last: date(2026, 12, 19)},
		{Name: "махи", Entries: 3, Days: 2, First: date(2026, 12, 10), Last: date(2026, 12, 12)},
		{Name: "планка", Entries: 1, Days: 1, First: date(2026, 12, 10), Last: date(2026, 12, 10)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Exercises:\n got  %+v\n want %+v", got, want)
	}

	names, err := s.ExerciseNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"махи", "отжимания", "планка"}) {
		t.Errorf("ExerciseNames = %v", names)
	}
}

func TestRenameExercise(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seed(t, s, map[string][]string{"2026-12-19": {"свинг 16 5x20", "свинг 16 10"}})

	got, err := s.RenameExercise(ctx, "Свинг", "  махи   гирей ")
	if err != nil {
		t.Fatal(err)
	}
	if got != (Rename{From: "свинг", To: "махи гирей"}) {
		t.Errorf("rename = %+v", got)
	}

	// Changing only the case keeps the exercise and updates its spelling.
	if got, err = s.RenameExercise(ctx, "махи гирей", "Махи гирей"); err != nil || got.Merged {
		t.Fatalf("case-only rename = %+v, %v", got, err)
	}

	names, _ := s.ExerciseNames(ctx)
	if !reflect.DeepEqual(names, []string{"Махи гирей"}) {
		t.Errorf("names after rename = %v", names)
	}
	records, _ := s.AllEntries(ctx)
	for _, r := range records {
		if r.Exercise != "Махи гирей" {
			t.Errorf("entry still named %q", r.Exercise)
		}
	}
}

func TestRenameExerciseMerges(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seed(t, s, map[string][]string{
		"2026-12-18": {"Махи 16 5x20"},
		"2026-12-19": {"свинг 16 3x10", "свинг 16 15", "планка 60s"},
	})

	got, err := s.RenameExercise(ctx, "свинг", "махи")
	if err != nil {
		t.Fatal(err)
	}
	want := Rename{From: "свинг", To: "Махи", Merged: true, Moved: 2}
	if got != want {
		t.Errorf("merge = %+v, want %+v", got, want)
	}

	list, err := s.Exercises(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "Махи" || list[0].Entries != 3 || list[0].Days != 2 {
		t.Errorf("exercises after merge = %+v", list)
	}
}

func TestRenameExerciseErrors(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seed(t, s, map[string][]string{"2026-12-19": {"махи 16 5x20"}})

	if _, err := s.RenameExercise(ctx, "свинг", "махи"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown source: %v, want ErrNotFound", err)
	}
	if _, err := s.RenameExercise(ctx, "махи", "16"); err == nil {
		t.Error("renamed to a name without letters")
	}

	names, _ := s.ExerciseNames(ctx)
	if !reflect.DeepEqual(names, []string{"махи"}) {
		t.Errorf("failed renames changed names: %v", names)
	}
}
