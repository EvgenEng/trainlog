package workout

import "testing"

func TestParseGoalTarget(t *testing.T) {
	tests := []struct {
		in   string
		kind GoalKind
		n    int64
	}{
		{"1000", GoalReps, 1000},
		{"0", GoalReps, 0},
		{"2000кг", GoalVolume, 2_000_000},
		{"2000KG", GoalVolume, 2_000_000},
		{"1500,5кг", GoalVolume, 1_500_500},
		{"10мин", GoalTime, 600},
		{"10м", GoalTime, 600},
		{"1m30s", GoalTime, 90},
		{"90с", GoalTime, 90},
		{"2ч", GoalTime, 7200},
	}
	for _, tt := range tests {
		kind, n, err := ParseGoalTarget(tt.in)
		if err != nil || kind != tt.kind || n != tt.n {
			t.Errorf("ParseGoalTarget(%q) = %q, %d, %v; want %q, %d", tt.in, kind, n, err, tt.kind, tt.n)
		}
	}

	for _, in := range []string{"", "много", "-5", "100001", "кг", "0кг", "2000000кг", "1.5s", "200ч", "x10", "10кг5"} {
		if kind, n, err := ParseGoalTarget(in); err == nil {
			t.Errorf("ParseGoalTarget(%q) = %q, %d; want an error", in, kind, n)
		}
	}
}
