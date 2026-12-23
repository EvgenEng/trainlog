package workout

import (
	"testing"
	"time"
)

func TestEntryTotals(t *testing.T) {
	tests := []struct {
		name         string
		e            Entry
		wantReps     int
		wantDuration time.Duration
		wantVolume   Weight
	}{
		{
			name:       "weighted reps",
			e:          Entry{Weight: 16 * Kilogram, Sets: reps(20, 20, 20, 20, 20)},
			wantReps:   100,
			wantVolume: 1600 * Kilogram,
		},
		{
			name:       "fractional weight is exact",
			e:          Entry{Weight: 16500 * Gram, Sets: reps(20)},
			wantReps:   20,
			wantVolume: 330 * Kilogram,
		},
		{
			name:     "bodyweight has no volume",
			e:        Entry{Sets: reps(20, 18, 15)},
			wantReps: 53,
		},
		{
			name:         "timed",
			e:            Entry{Weight: 16 * Kilogram, Sets: timed(30*time.Second, 45*time.Second)},
			wantDuration: 75 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.e.TotalReps(); got != tt.wantReps {
				t.Errorf("TotalReps() = %d, want %d", got, tt.wantReps)
			}
			if got := tt.e.TotalDuration(); got != tt.wantDuration {
				t.Errorf("TotalDuration() = %v, want %v", got, tt.wantDuration)
			}
			if got := tt.e.Volume(); got != tt.wantVolume {
				t.Errorf("Volume() = %v, want %v", got, tt.wantVolume)
			}
		})
	}
}

func TestEntryFormatting(t *testing.T) {
	tests := []struct {
		e            Entry
		wantSets     string
		wantNotation string
	}{
		{Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20, 20, 20, 20, 20)}, "5×20", "махи 16 5x20"},
		{Entry{Exercise: "махи", Weight: 16 * Kilogram, Sets: reps(20)}, "20", "махи 16 20"},
		{Entry{Exercise: "отжимания", Weight: 0, Sets: reps(20, 18, 15)}, "20+18+15", "отжимания 20+18+15"},
		{Entry{Exercise: "жим", Weight: 16500 * Gram, Sets: reps(8, 8)}, "2×8", "жим 16,5 2x8"},
		{Entry{Exercise: "планка", Weight: 0, Sets: timed(time.Minute, time.Minute, time.Minute)}, "3×1 мин", "планка 3x60s"},
		{Entry{Exercise: "планка", Weight: 0, Sets: timed(90*time.Second, 60*time.Second)}, "1 мин 30 с + 1 мин", "планка 90s+60s"},
	}

	for _, tt := range tests {
		t.Run(tt.wantNotation, func(t *testing.T) {
			if got := tt.e.FormatSets(); got != tt.wantSets {
				t.Errorf("FormatSets() = %q, want %q", got, tt.wantSets)
			}
			if got := tt.e.Notation(); got != tt.wantNotation {
				t.Errorf("Notation() = %q, want %q", got, tt.wantNotation)
			}
		})
	}
}

func TestWeightString(t *testing.T) {
	tests := []struct {
		w    Weight
		want string
	}{
		{16 * Kilogram, "16 кг"},
		{16500 * Gram, "16,5 кг"},
		{16250 * Gram, "16,25 кг"},
		{16005 * Gram, "16,005 кг"},
		{500 * Gram, "0,5 кг"},
		{1600 * Kilogram, "1600 кг"},
	}
	for _, tt := range tests {
		if got := tt.w.String(); got != tt.want {
			t.Errorf("Weight(%d).String() = %q, want %q", tt.w, got, tt.want)
		}
	}
}

func TestWeightFormat(t *testing.T) {
	tests := []struct {
		w         Weight
		sep, want string
	}{
		{16 * Kilogram, ".", "16"},
		{16500 * Gram, ".", "16.5"},
		{16500 * Gram, ",", "16,5"},
		{1250 * Gram, ".", "1.25"},
		{0, ".", "0"},
	}
	for _, tt := range tests {
		if got := tt.w.Format(tt.sep); got != tt.want {
			t.Errorf("Weight(%d).Format(%q) = %q, want %q", tt.w, tt.sep, got, tt.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0 с"},
		{45 * time.Second, "45 с"},
		{2 * time.Minute, "2 мин"},
		{90 * time.Second, "1 мин 30 с"},
		{time.Hour + 5*time.Second, "1 ч 5 с"},
		{1499 * time.Millisecond, "1 с"},
	}
	for _, tt := range tests {
		if got := FormatDuration(tt.d); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestExerciseKey(t *testing.T) {
	tests := []struct{ in, want string }{
		{"махи", "махи"},
		{"Гоблет  Присед", "гоблет присед"},
		{"  присёд ", "присед"},
		{"ЁЛКА", "елка"},
	}
	for _, tt := range tests {
		if got := ExerciseKey(tt.in); got != tt.want {
			t.Errorf("ExerciseKey(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
