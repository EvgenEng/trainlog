package workout

import (
	"math"
	"strconv"
	"strings"
)

// Weight is a load in grams. Integer grams keep arithmetic exact:
// 16.5 kg × 20 reps is 330000 g, not 329999.99999.
type Weight int64

// Units for building weights: 16 * Kilogram, 500 * Gram.
const (
	Gram     Weight = 1
	Kilogram        = 1000 * Gram

	maxWeight = 500 * Kilogram
)

// Kilograms returns the weight as a float for display and statistics.
func (w Weight) Kilograms() float64 {
	return float64(w) / float64(Kilogram)
}

// String formats the weight the Russian way: "16 кг", "16,5 кг".
func (w Weight) String() string {
	return w.Format(",") + " кг"
}

// Format renders the number of kilograms without a unit, using sep as the
// decimal separator and no trailing zeros: "16", "16,5", "16.25".
func (w Weight) Format(sep string) string {
	kg, g := int64(w/Kilogram), int64(w%Kilogram)
	if g == 0 {
		return strconv.FormatInt(kg, 10)
	}
	frac := strings.TrimRight(strconv.FormatInt(1000+g, 10)[1:], "0")
	return strconv.FormatInt(kg, 10) + sep + frac
}

var weightSuffixes = []string{"kg", "кг"}

// parseKilograms accepts "16", "16kg", "16кг", "16.5" and "16,5".
// At most three fractional digits are allowed so that the value maps
// to whole grams without rounding. Range checks are left to the caller.
func parseKilograms(s string) (Weight, bool) {
	s = strings.ToLower(s)
	for _, suffix := range weightSuffixes {
		if trimmed, ok := strings.CutSuffix(s, suffix); ok {
			s = trimmed
			break
		}
	}

	intPart, fracPart, hasFrac := strings.Cut(strings.Replace(s, ",", ".", 1), ".")
	if !isDigits(intPart) || (hasFrac && !isDigits(fracPart)) || len(fracPart) > 3 {
		return 0, false
	}

	kg, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || kg > math.MaxInt64/int64(Kilogram) {
		return 0, false
	}
	w := Weight(kg) * Kilogram

	if fracPart != "" {
		g, _ := strconv.ParseInt((fracPart + "00")[:3], 10, 64)
		w += Weight(g)
	}
	return w, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
