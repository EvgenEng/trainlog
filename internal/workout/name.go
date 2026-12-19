package workout

// CleanName normalizes whitespace in an exercise name and checks that it is
// usable: "  гоблет   присед " becomes "гоблет присед".
func CleanName(name string) (string, error) {
	clean := normalizeSpace(name)
	if !hasLetter(clean) {
		return "", &ParseError{Token: name, Reason: "в названии упражнения должны быть буквы"}
	}
	return clean, nil
}

// Closest returns the name from candidates that name is most likely a typo
// of, such as "махи" for "мхаи". It reports false when nothing is close
// enough or when name matches a candidate exactly.
func Closest(name string, candidates []string) (string, bool) {
	key := []rune(ExerciseKey(name))
	limit := 1
	if len(key) > 5 {
		limit = 2
	}

	best, bestDist := "", limit+1
	for _, c := range candidates {
		d := editDistance(key, []rune(ExerciseKey(c)))
		if d == 0 {
			return "", false
		}
		if d < bestDist {
			best, bestDist = c, d
		}
	}
	return best, best != ""
}

// editDistance is the optimal string alignment distance: the number of
// insertions, deletions, substitutions and swaps of adjacent characters
// needed to turn a into b. Swaps matter: "мхаи" is one typo away from "махи".
func editDistance(a, b []rune) int {
	// Three rolling rows: the swap rule looks two rows back.
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}
