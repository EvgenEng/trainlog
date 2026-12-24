package storage

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func TestGoals(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	if got, err := s.Goals(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty store: %v, %v", got, err)
	}

	for _, g := range []workout.Goal{
		{Exercise: "Махи", Kind: workout.GoalReps, Target: 1000},
		{Kind: workout.GoalDays, Target: 4},
		{Exercise: "Планка", Kind: workout.GoalTime, Target: 600},
	} {
		if err := s.SetGoal(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	// The same exercise in another spelling replaces its goal.
	if err := s.SetGoal(ctx, workout.Goal{Exercise: "махи", Kind: workout.GoalVolume, Target: 2_000_000}); err != nil {
		t.Fatal(err)
	}

	want := []workout.Goal{
		{Kind: workout.GoalDays, Target: 4},
		{Exercise: "махи", Kind: workout.GoalVolume, Target: 2_000_000},
		{Exercise: "Планка", Kind: workout.GoalTime, Target: 600},
	}
	if got, err := s.Goals(ctx); err != nil || !slices.Equal(got, want) {
		t.Errorf("goals = %v, %v\nwant %v", got, err, want)
	}

	if err := s.RemoveGoal(ctx, "МАХИ"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGoal(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGoal(ctx, "махи"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing a missing goal: %v", err)
	}
	if got, _ := s.Goals(ctx); len(got) != 1 || got[0].Exercise != "Планка" {
		t.Errorf("goals left: %v", got)
	}

	if err := s.SetGoal(ctx, workout.Goal{Exercise: "x", Kind: workout.GoalReps}); err == nil {
		t.Error("a goal of zero was accepted")
	}
}

func TestLightEntries(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	day := workout.Date{Year: 2026, Month: 12, Day: 19}

	light, err := workout.ParseLine("растяжка 3x60s")
	if err != nil {
		t.Fatal(err)
	}
	light.Light = true
	heavy, err := workout.ParseLine("махи 16 5x20")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Add(ctx, day, light)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Add(ctx, day, heavy)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, a.ID); !got.Light {
		t.Error("the light entry lost its mark")
	}
	if got, _ := s.Get(ctx, b.ID); got.Light {
		t.Error("the other entry became light")
	}

	// The mark can be changed by an update, and is read back with the list.
	heavy.Light = true
	if _, _, err := s.Update(ctx, b.ID, day, heavy); err != nil {
		t.Fatal(err)
	}
	list, err := s.Entries(ctx, day, day)
	if err != nil || len(list) != 2 || !list[0].Light || !list[1].Light {
		t.Errorf("entries = %v, %v", list, err)
	}
}
