package cli

import (
	"strings"
	"testing"
)

// usualWeeks records four ordinary training days, 1000 kg each, in the weeks
// before fixedNow (Sat 19 Dec), so that a heavier day stands out.
func usualWeeks(c *cli) {
	for _, day := range []string{"02.12", "05.12", "09.12", "12.12"} {
		c.ok("add", "-d", day, "махи", "20", "5x10") // 1000 kg
	}
}

func TestGoalSetAndShow(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("goal"); !strings.Contains(got, "Целей на неделю нет.") || !strings.Contains(got, "trainlog goal махи 1000") {
		t.Errorf("no goals:\n%s", got)
	}

	c.ok("add", "-d", "14.12", "махи", "16", "5x20")
	c.ok("add", "-d", "16.12", "Махи", "16", "3x20")
	c.ok("add", "-d", "17.12", "планка", "3x60s")
	c.ok("add", "-d", "17.12", "растяжка", "20мин", "--light")

	got := c.ok("goal", "МАХИ", "200")
	want := "Цель на неделю: махи — 200 повторов.\n\n" +
		"Цели на неделю: 14–20 декабря (идёт 6-й день)\n\n" +
		"  махи   160 из 200 повторов   ▓▓▓▓▓▓▓▓▓░░░ 80%   ещё 40, по 20 в день\n"
	if got != want {
		t.Errorf("set a goal:\n%s\nwant:\n%s", got, want)
	}

	c.ok("goal", "планка", "5мин")
	c.ok("goal", "--days", "4")
	c.ok("goal", "махи", "2000кг")
	got = c.ok("goal")
	for _, line := range []string{
		"Тренировочных дней   3 из 4 дней",
		"ещё 1 день",
		"махи                 2560 из 2000 кг",
		"✓ выполнено",
		"планка               3 мин из 5 мин",
		"ещё 2 мин, по 1 мин в день",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("goals do not contain %q:\n%s", line, got)
		}
	}

	// Another week has nothing done.
	if got := c.ok("goal", "-d", "10.12"); !strings.Contains(got, "Цели на неделю: 7–13 декабря\n") || !strings.Contains(got, "0 из 2000 кг") {
		t.Errorf("past week:\n%s", got)
	}
}

func TestGoalChanges(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "махи", "16", "5x20")

	c.ok("goal", "махи", "100")
	c.ok("goal", "махи", "50") // replaces
	if got := c.ok("goal"); strings.Count(got, "махи") != 1 || !strings.Contains(got, "100 из 50 повторов") {
		t.Errorf("a replaced goal:\n%s", got)
	}

	if got := c.ok("goal", "махи", "0"); !strings.HasPrefix(got, "Цель убрана: махи.\n") || !strings.Contains(got, "Целей на неделю не осталось.") {
		t.Errorf("remove:\n%s", got)
	}
	if got := c.fail("goal", "махи", "0"); !strings.Contains(got, "цели для «махи» нет") {
		t.Errorf("remove a missing goal: %s", got)
	}

	c.ok("goal", "--days", "3")
	if got := c.ok("goal", "--days", "0"); !strings.HasPrefix(got, "Цель убрана: Тренировочных дней.") {
		t.Errorf("remove days:\n%s", got)
	}
	if got := c.fail("goal", "--days", "0"); !strings.Contains(got, "цели на число дней нет") {
		t.Errorf("remove missing days goal: %s", got)
	}
}

func TestGoalArguments(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "махи", "16", "5x20")

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"goal", "махи"}, "укажите цель"},
		{[]string{"goal", "махи", "много"}, "не понимаю цель"},
		{[]string{"goal", "махи", "100001"}, "не больше 100000"},
		{[]string{"goal", "123", "100"}, "должны быть буквы"},
		{[]string{"goal", "--days", "8"}, "число от 0 до 7"},
		{[]string{"goal", "--days", "-1"}, "число от 0 до 7"},
		{[]string{"goal", "--days", "3", "махи"}, "--days ставит цель"},
		{[]string{"goal", "-d", "25.12"}, "не началась"},
	}
	for _, tt := range tests {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want it to contain %q", tt.args, got, tt.want)
		}
	}
	if got := c.ok("goal"); !strings.Contains(got, "Целей на неделю нет.") {
		t.Errorf("a failed command left a goal:\n%s", got)
	}
}

func TestGoalForNewExercise(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "махи", "16", "5x20")

	if got := c.ok("goal", "подтягивания", "30"); !strings.HasPrefix(got, "Упражнения «подтягивания» пока нет в дневнике: цель начнёт считаться с первой записи.\n") {
		t.Errorf("new exercise:\n%s", got)
	}
	if got := c.ok("goal", "мхаи", "30"); !strings.Contains(got, "похоже на «махи»") {
		t.Errorf("typo:\n%s", got)
	}
}

func TestGoalLinesAfterAdd(t *testing.T) {
	c := newCLI(t)
	c.ok("goal", "махи", "250")
	c.ok("goal", "--days", "2")

	got := c.ok("add", "махи", "16", "5x20")
	if !strings.Contains(got, "Цель недели: махи — 100 из 250 повторов (40%)\n") ||
		!strings.Contains(got, "Тренировочных дней на неделе: 1 из 2 дней\n") {
		t.Errorf("first entry:\n%s", got)
	}
	// A second entry of the same day does not move the goal of days.
	got = c.ok("add", "махи", "16", "5x20")
	if !strings.Contains(got, "(80%)") || strings.Contains(got, "Тренировочных дней") {
		t.Errorf("second entry:\n%s", got)
	}
	got = c.ok("add", "-d", "18.12", "махи", "16", "3x20")
	if !strings.Contains(got, "Цель недели выполнена: махи — 260 из 250 повторов (104%)\n") ||
		!strings.Contains(got, "Тренировочных дней на неделе: 2 из 2 дней — цель недели выполнена\n") {
		t.Errorf("reaching the goals:\n%s", got)
	}
	// Past the goal it is only a progress line.
	if got := c.ok("add", "махи", "16", "1x10"); !strings.Contains(got, "Цель недели: махи — 270 из 250") {
		t.Errorf("after the goal:\n%s", got)
	}
	// Other exercises, light entries and other weeks say nothing.
	if got := c.ok("add", "отжимания", "20"); strings.Contains(got, "Цель") {
		t.Errorf("another exercise:\n%s", got)
	}
	if got := c.ok("add", "-d", "10.12", "махи", "16", "5x20"); strings.Contains(got, "Цель") {
		t.Errorf("another week:\n%s", got)
	}
}

func TestGoalsInWeek(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "-d", "17.12", "махи", "16", "5x20")

	if got := c.ok("week"); strings.Contains(got, "Цели") {
		t.Errorf("goals without goals:\n%s", got)
	}
	c.ok("goal", "махи", "400")
	got := c.ok("week")
	if !strings.Contains(got, "\nЦели на неделю\n  махи   100 из 400 повторов   ▓▓▓░░░░░░░░░ 25%   ещё 300, по 150 в день\n") {
		t.Errorf("week:\n%s", got)
	}
	// Only the running week shows goals.
	if got := c.ok("week", "-d", "10.12"); strings.Contains(got, "Цели") {
		t.Errorf("past week:\n%s", got)
	}
	if got := c.ok("month"); strings.Contains(got, "Цели") {
		t.Errorf("month:\n%s", got)
	}
}

func TestLightEntries(t *testing.T) {
	c := newCLI(t)

	got := c.ok("add", "растяжка", "20мин", "--light")
	if !strings.HasPrefix(got, "Записано (лёгкая): растяжка, 20 мин") {
		t.Errorf("add --light:\n%s", got)
	}
	if got := c.ok("today"); !strings.Contains(got, "    ↳ лёгкая\n") {
		t.Errorf("today:\n%s", got)
	}

	c.ok("add", "махи", "16", "5x20")
	if got := c.ok("today", "--ids"); strings.Count(got, "лёгкая") != 1 {
		t.Errorf("only one entry is light:\n%s", got)
	}

	// edit keeps the mark, and --light changes it either way.
	c.ok("edit", "1", "--note", "после тренировки")
	if got := c.ok("today"); !strings.Contains(got, "↳ лёгкая") {
		t.Errorf("edit lost the mark:\n%s", got)
	}
	c.ok("edit", "1", "--light=false")
	if got := c.ok("today"); strings.Contains(got, "лёгкая") {
		t.Errorf("the mark stayed:\n%s", got)
	}
	c.ok("edit", "2", "--light")
	if got := c.ok("today"); !strings.Contains(got, "↳ лёгкая") {
		t.Errorf("the mark was not set:\n%s", got)
	}
}

func TestRecoveryAfterAdd(t *testing.T) {
	c := newCLI(t)
	usualWeeks(c)

	got := c.ok("add", "махи", "20", "5x10")
	if strings.Contains(got, "Завтра") || strings.Contains(got, "лёгкая") {
		t.Errorf("an ordinary day:\n%s", got)
	}

	c.ok("undo")
	got = c.ok("add", "махи", "20", "5x14") // 1400 kg
	want := "Тяжёлый день: объём 1400 кг при обычных 1000 кг.\n" +
		"Завтра лучше лёгкая нагрузка или отдых. Запись с --light серию не прерывает.\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("a heavy day:\n%s", got)
	}

	// A light entry is what the advice asks for, so it brings no advice itself.
	if got := c.ok("add", "растяжка", "20мин", "--light"); strings.Contains(got, "Завтра") {
		t.Errorf("a light day:\n%s", got)
	}

	// Entries for other days are history, not a reason for advice today.
	if got := c.ok("add", "-d", "18.12", "махи", "20", "5x20"); strings.Contains(got, "Завтра") {
		t.Errorf("a past day:\n%s", got)
	}
}

func TestRecoveryInToday(t *testing.T) {
	c := newCLI(t)
	usualWeeks(c)
	c.ok("add", "-d", "18.12", "махи", "20", "5x14") // 1400 kg yesterday

	got := c.ok("today")
	want := "Сегодня записей нет.\nДобавить: trainlog add махи 16 5x20\n\n" +
		"Вчера был тяжёлый день: объём 1400 кг при обычных 1000 кг.\n" +
		"Сегодня лучше лёгкая нагрузка или отдых: прогулка, растяжка, махи с малым весом.\n" +
		"Записать лёгкую: trainlog add растяжка 20мин --light\n"
	if got != want {
		t.Errorf("today:\n%s\nwant:\n%s", got, want)
	}

	// The advice is about now: a past day has none.
	if got := c.ok("today", "-d", "18.12"); strings.Contains(got, "лучше") {
		t.Errorf("a past day:\n%s", got)
	}

	// A light workout answers it.
	c.ok("add", "растяжка", "20мин", "--light")
	if got := c.ok("today"); strings.Contains(got, "лучше") {
		t.Errorf("after a light workout:\n%s", got)
	}
}

func TestRecoveryWithStreak(t *testing.T) {
	c := newCLI(t)
	for _, day := range []string{"16.12", "17.12", "18.12"} {
		c.ok("add", "-d", day, "махи", "16", "5x20")
	}
	got := c.ok("today")
	want := "Сегодня записей нет.\nДобавить: trainlog add махи 16 5x20\n" +
		"Серия: 3 дня подряд (рекорд) — сегодня её можно продолжить\n\n" +
		"Вчера был 3-й день с нагрузкой подряд.\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("today:\n%s", got)
	}
}

func TestHintsOff(t *testing.T) {
	for _, value := range []string{"off", "OFF", "0", "no", "false", "нет"} {
		c := newCLI(t)
		c.env[hintsEnv] = value
		usualWeeks(c)
		c.ok("add", "-d", "18.12", "махи", "20", "5x14")
		if got := c.ok("today"); strings.Contains(got, "лучше") {
			t.Errorf("%s: hint in today:\n%s", value, got)
		}
		if got := c.ok("add", "махи", "20", "5x14"); strings.Contains(got, "Завтра") {
			t.Errorf("%s: hint after add:\n%s", value, got)
		}
	}

	// Goals are not hints: they stay.
	c := newCLI(t)
	c.env[hintsEnv] = "off"
	c.ok("goal", "махи", "100")
	if got := c.ok("add", "махи", "16", "5x20"); !strings.Contains(got, "Цель недели") {
		t.Errorf("goals vanished with the hints:\n%s", got)
	}
}
