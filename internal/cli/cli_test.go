package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/buildinfo"
	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

// Saturday, 19 December 2026.
var fixedNow = time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)

type cli struct {
	t   *testing.T
	app *app
	env map[string]string
}

// newCLI returns a harness with a fixed clock and a fresh database in a
// temporary directory, configured the way a user would: via $TRAINLOG_DB.
func newCLI(t *testing.T) *cli {
	t.Helper()
	db := filepath.Join(t.TempDir(), "trainlog.db")
	env := map[string]string{dbEnv: db}
	return &cli{t: t, env: env, app: &app{
		now:    func() time.Time { return fixedNow },
		getenv: func(k string) string { return env[k] },
	}}
}

func (c *cli) run(args ...string) (code int, stdout, stderr string) {
	c.t.Helper()
	return c.runIn("", args...)
}

// runIn runs a command with input as what the user types.
func (c *cli) runIn(input string, args ...string) (code int, stdout, stderr string) {
	c.t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), c.app, args, strings.NewReader(input), &out, &errOut)
	return code, out.String(), errOut.String()
}

// ok runs a command that must succeed and returns its output.
func (c *cli) ok(args ...string) string {
	c.t.Helper()
	code, stdout, stderr := c.run(args...)
	if code != 0 {
		c.t.Fatalf("%v: exit code %d, stderr: %s", args, code, stderr)
	}
	return stdout
}

// fail runs a command that must fail and returns its error output.
func (c *cli) fail(args ...string) string {
	c.t.Helper()
	code, stdout, stderr := c.run(args...)
	if code != 1 || stdout != "" {
		c.t.Fatalf("%v: exit code %d, stdout %q, want failure", args, code, stdout)
	}
	if !strings.HasPrefix(stderr, "trainlog: ") || strings.Count(stderr, "\n") != 1 {
		c.t.Errorf("%v: stderr = %q, want a single trainlog-prefixed line", args, stderr)
	}
	return stderr
}

func TestRunUsesRealEnvironment(t *testing.T) {
	var out bytes.Buffer
	if code := Run(context.Background(), []string{"version", "--short"}, strings.NewReader(""), &out, &out); code != 0 {
		t.Fatalf("exit code %d: %s", code, out.String())
	}
}

func TestVersion(t *testing.T) {
	c := newCLI(t)
	want := buildinfo.Get()

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"version"}, want.String() + "\n"},
		{[]string{"version", "--short"}, want.Version + "\n"},
		{[]string{"--version"}, "trainlog " + want.Version + "\n"},
		{[]string{"-v"}, "trainlog " + want.Version + "\n"},
	}
	for _, tt := range tests {
		if got := c.ok(tt.args...); got != tt.want {
			t.Errorf("%v: %q, want %q", tt.args, got, tt.want)
		}
	}
}

func TestAddAndToday(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("today"); got != "Сегодня записей нет.\nДобавить: trainlog add махи 16 5x20\n" {
		t.Errorf("empty today: %q", got)
	}

	adds := []struct {
		args []string
		want string
	}{
		{[]string{"add", "махи", "16", "5x20"}, "Записано: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг\n"},
		{[]string{"a", "Отжимания", "20+18+15"}, "Записано: Отжимания, 20+18+15 — 53 повтора\n"},
		{[]string{"add", "отжимания", "21"}, "Записано: Отжимания, 21 — 21 повтор\n"},
		{[]string{"add", "планка", "3x60s"}, "Записано: планка, 3×1 мин — 3 мин\n"},
		{[]string{"add", "--date", "вчера", "гоблет", "присед", "16", "4x12"}, "Записано на 18 декабря: гоблет присед, 16 кг, 4×12 — 48 повторов, объём 768 кг\n"},
	}
	for _, tt := range adds {
		if got := c.ok(tt.args...); got != tt.want {
			t.Errorf("%v:\n got  %q\n want %q", tt.args, got, tt.want)
		}
	}

	wantToday := "Сегодня, суббота, 19 декабря\n" +
		"\n" +
		"  махи        16 кг   5×20       100 повторов   объём 1600 кг\n" +
		"  Отжимания           20+18+15   53 повтора\n" +
		"  Отжимания           21         21 повтор\n" +
		"  планка              3×1 мин    3 мин\n" +
		"\n" +
		"Итого: 3 упражнения, 174 повтора, объём 1600 кг, время 3 мин\n" +
		"Серия: 2 дня подряд (рекорд)\n"
	if got := c.ok("today"); got != wantToday {
		t.Errorf("today:\n%s\nwant:\n%s", got, wantToday)
	}

	wantYesterday := "Вчера, пятница, 18 декабря\n" +
		"\n" +
		"  гоблет присед   16 кг   4×12   48 повторов   объём 768 кг\n" +
		"\n" +
		"Итого: 1 упражнение, 48 повторов, объём 768 кг\n"
	if got := c.ok("t", "-d", "вчера"); got != wantYesterday {
		t.Errorf("yesterday:\n%s\nwant:\n%s", got, wantYesterday)
	}

	if got := c.ok("today", "--date", "01.12"); got != "За 1 декабря записей нет.\nДобавить: trainlog add махи 16 5x20\n" {
		t.Errorf("empty past day: %q", got)
	}
}

func TestDBFlagOverridesEnvironment(t *testing.T) {
	c := newCLI(t)
	other := filepath.Join(t.TempDir(), "другая", "база.db")

	c.ok("--db", other, "add", "махи", "16", "10")

	if got := c.ok("today"); !strings.HasPrefix(got, "Сегодня записей нет.") {
		t.Errorf("entry leaked into the $TRAINLOG_DB database:\n%s", got)
	}
	if got := c.ok("today", "--db", other); !strings.Contains(got, "махи") {
		t.Errorf("entry missing from --db database:\n%s", got)
	}
}

func TestAddErrors(t *testing.T) {
	c := newCLI(t)

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"add"}, "нужны упражнение и подходы"},
		{[]string{"add", "махи", "16", "5y20"}, "не понимаю подходы"},
		{[]string{"add", "--date", "завтра", "махи", "10"}, "не понимаю дату"},
		{[]string{"add", "--date", "2026-12-20", "махи", "10"}, "будущую дату"},
		{[]string{"today", "--date", "32.12"}, "не понимаю дату"},
		{[]string{"today", "extra"}, "unknown command"},
	}
	for _, tt := range tests {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want it to contain %q", tt.args, got, tt.want)
		}
	}

	if got := c.ok("today"); !strings.HasPrefix(got, "Сегодня записей нет.") {
		t.Errorf("failed adds left entries behind:\n%s", got)
	}
}

func TestCheck(t *testing.T) {
	c := newCLI(t)

	tests := []struct {
		args []string
		want string
	}{
		{
			[]string{"check", "махи", "16", "5x20"},
			"Упражнение:  махи\nВес:         16 кг\nПодходы:     5×20\nПовторы:     100\nОбъём:       1600 кг\n",
		},
		{
			[]string{"check", "отжимания", "20+18+15"},
			"Упражнение:  отжимания\nВес:         собственный\nПодходы:     20+18+15\nПовторы:     53\n",
		},
		{
			[]string{"check", "планка", "30s+45s"},
			"Упражнение:  планка\nВес:         собственный\nПодходы:     30 с + 45 с\nВремя:       1 мин 15 с\n",
		},
	}
	for _, tt := range tests {
		if got := c.ok(tt.args...); got != tt.want {
			t.Errorf("%v:\n%s\nwant:\n%s", tt.args, got, tt.want)
		}
	}

	for _, args := range [][]string{{"check"}, {"check", "махи"}, {"check", "махи", "16", "5y20"}} {
		c.fail(args...)
	}
}

func TestHelpIsLocalized(t *testing.T) {
	out := newCLI(t).ok("--help")
	for _, s := range []string{"Использование:", "Команды:", "add", "today", "log", "week", "month", "records", "exercises", "rename", "export", "backup", "edit", "delete", "undo", "check", "показать справку", "--db file"} {
		if !strings.Contains(out, s) {
			t.Errorf("help lacks %q:\n%s", s, out)
		}
	}
	if !strings.Contains(out, "completion") {
		t.Errorf("completion command should be listed:\n%s", out)
	}
}

func TestErrors(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{{"nope"}, {"version", "extra"}, {"version", "--nope"}} {
		c.fail(args...)
	}
}

func TestPlural(t *testing.T) {
	tests := map[int]string{
		0: "повторов", 1: "повтор", 2: "повтора", 4: "повтора", 5: "повторов",
		11: "повторов", 12: "повторов", 14: "повторов", 21: "повтор", 22: "повтора",
		101: "повтор", 111: "повторов", 1004: "повтора",
	}
	for n, want := range tests {
		if got := plural(n, "повтор", "повтора", "повторов"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestParseDay(t *testing.T) {
	today := workout.Date{Year: 2026, Month: time.December, Day: 19}

	tests := map[string]workout.Date{
		"":           today,
		"сегодня":    today,
		"Вчера":      {Year: 2026, Month: time.December, Day: 18},
		"yesterday":  {Year: 2026, Month: time.December, Day: 18},
		"позавчера":  {Year: 2026, Month: time.December, Day: 17},
		"2025-03-08": {Year: 2025, Month: time.March, Day: 8},
		"08.03.2025": {Year: 2025, Month: time.March, Day: 8},
		"8.3.2025":   {Year: 2025, Month: time.March, Day: 8},
		"18.12":      {Year: 2026, Month: time.December, Day: 18},
		"1.2":        {Year: 2026, Month: time.February, Day: 1},
	}
	for in, want := range tests {
		got, err := parseDay(in, today)
		if err != nil || got != want {
			t.Errorf("parseDay(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	for _, bad := range []string{"завтра", "29.02", "31.04", "2026/12/18", "18-12"} {
		if _, err := parseDay(bad, today); err == nil {
			t.Errorf("parseDay(%q) succeeded", bad)
		}
	}
}

func TestDayTitle(t *testing.T) {
	today := workout.Date{Year: 2026, Month: time.December, Day: 19}
	tests := []struct {
		d    workout.Date
		want string
	}{
		{today, "Сегодня, суббота, 19 декабря"},
		{today.AddDays(-1), "Вчера, пятница, 18 декабря"},
		{today.AddDays(-5), "Понедельник, 14 декабря"},
		{workout.Date{Year: 2025, Month: time.May, Day: 1}, "Четверг, 1 мая 2025"},
	}
	for _, tt := range tests {
		if got := dayTitle(tt.d, today); got != tt.want {
			t.Errorf("dayTitle(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestLog(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("log"); got != "За 7 дней записей нет.\n" {
		t.Errorf("empty log: %q", got)
	}

	c.ok("add", "-d", "10.12", "отжимания", "30")
	c.ok("add", "-d", "позавчера", "махи", "16", "3x15")
	c.ok("add", "-d", "позавчера", "планка", "2x45s")
	c.ok("add", "махи", "16", "5x20")

	want := "Четверг, 17 декабря\n" +
		"  махи     16 кг   3×15     45 повторов   объём 720 кг\n" +
		"  планка           2×45 с   1 мин 30 с\n" +
		"  Итого: 2 упражнения, 45 повторов, объём 720 кг, время 1 мин 30 с\n" +
		"\n" +
		"Сегодня, суббота, 19 декабря\n" +
		"  махи   16 кг   5×20   100 повторов   объём 1600 кг\n" +
		"  Итого: 1 упражнение, 100 повторов, объём 1600 кг\n" +
		"\n" +
		"За 7 дней: 2 тренировки, 2 упражнения, 145 повторов, объём 2320 кг, время 1 мин 30 с\n"
	if got := c.ok("log"); got != want {
		t.Errorf("log:\n%s\nwant:\n%s", got, want)
	}

	if got := c.ok("l", "-n", "10"); !strings.Contains(got, "10 декабря") || !strings.HasSuffix(got, "За 10 дней: 3 тренировки, 3 упражнения, 175 повторов, объём 2320 кг, время 1 мин 30 с\n") {
		t.Errorf("log -n 10:\n%s", got)
	}
	if got := c.ok("log", "--days", "1"); !strings.HasPrefix(got, "Сегодня, суббота, 19 декабря\n") || !strings.HasSuffix(got, "За 1 день: 1 тренировка, 1 упражнение, 100 повторов, объём 1600 кг\n") {
		t.Errorf("log --days 1:\n%s", got)
	}

	for _, n := range []string{"0", "-1", "100000"} {
		if got := c.fail("log", "-n", n); !strings.Contains(got, "--days") {
			t.Errorf("log -n %s: %q", n, got)
		}
	}
}

func TestUndo(t *testing.T) {
	c := newCLI(t)

	if got := c.fail("undo"); !strings.Contains(got, "отменять нечего") {
		t.Errorf("undo on empty diary: %q", got)
	}

	c.ok("add", "махи", "16", "5x20")
	c.ok("add", "-d", "вчера", "планка", "3x60s")

	if got := c.ok("undo"); got != "Удалено (18 декабря): планка, 3×1 мин — 3 мин\n" {
		t.Errorf("first undo: %q", got)
	}
	if got := c.ok("undo"); got != "Удалено: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг\n" {
		t.Errorf("second undo: %q", got)
	}
	if got := c.ok("log"); got != "За 7 дней записей нет.\n" {
		t.Errorf("log after undo: %q", got)
	}
	c.fail("undo")
}

func TestGroupByDate(t *testing.T) {
	d := func(day int) storage.Record {
		return storage.Record{Dated: workout.Dated{Date: workout.Date{Year: 2026, Month: time.December, Day: day}}}
	}
	tests := []struct {
		in   []storage.Record
		want []int
	}{
		{nil, nil},
		{[]storage.Record{d(1)}, []int{1}},
		{[]storage.Record{d(1), d(1), d(2), d(5), d(5), d(5)}, []int{2, 1, 3}},
	}
	for _, tt := range tests {
		var sizes []int
		for _, g := range groupByDate(tt.in) {
			sizes = append(sizes, len(g))
		}
		if !reflect.DeepEqual(sizes, tt.want) {
			t.Errorf("groupByDate sizes = %v, want %v", sizes, tt.want)
		}
	}
}

func TestWeekAndMonth(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("week"); got != "Неделя 51: 14–20 декабря (идёт 6-й день)\n\nЗаписей нет.\n" {
		t.Errorf("empty week: %q", got)
	}

	// Previous week: 7–13 December. Its last day (13th) must not count when
	// comparing with the first six days of the current week.
	for _, args := range [][]string{
		{"-d", "07.12", "махи", "16", "5x20"},
		{"-d", "09.12", "планка", "2x60s"},
		{"-d", "13.12", "махи", "16", "10x20"},
		{"-d", "14.12", "махи", "16", "5x20"},
		{"-d", "14.12", "планка", "3x60s"},
		{"-d", "16.12", "отжимания", "25+20"},
		{"-d", "19.12", "Махи", "16", "3x20"},
	} {
		c.ok(append([]string{"add"}, args...)...)
	}

	wantWeek := "Неделя 51: 14–20 декабря (идёт 6-й день)\n" +
		"Для сравнения: 7–12 декабря\n" +
		"\n" +
		"  Тренировки   3         +1\n" +
		"  Повторы      205       +105%\n" +
		"  Объём        2560 кг   +60%\n" +
		"  Время        3 мин     +50%\n" +
		"\n" +
		"По упражнениям\n" +
		"  махи        2 тренировки   160 повторов   объём 2560 кг\n" +
		"  отжимания   1 тренировка   45 повторов\n" +
		"  планка      1 тренировка   3 мин\n" +
		"\n" +
		"Динамика за 8 недель (новее справа)\n" +
		"  Тренировки   ▁▁▁▁▁▁██\n" +
		"  Повторы      ▁▁▁▁▁▁█▆\n" +
		"  Объём        ▁▁▁▁▁▁█▅\n" +
		"  Время        ▁▁▁▁▁▁▆█\n"
	if got := c.ok("week"); got != wantWeek {
		t.Errorf("week:\n%s\nwant:\n%s", got, wantWeek)
	}

	// A finished week with nothing before it: no comparison column at all.
	wantPrev := "Неделя 50: 7–13 декабря\n" +
		"\n" +
		"  Тренировки   3\n" +
		"  Повторы      300\n" +
		"  Объём        4800 кг\n" +
		"  Время        2 мин\n" +
		"\n" +
		"По упражнениям\n" +
		"  махи     2 тренировки   300 повторов   объём 4800 кг\n" +
		"  планка   1 тренировка   2 мин\n"
	if got := c.ok("w", "-d", "10.12"); got != wantPrev {
		t.Errorf("previous week:\n%s\nwant:\n%s", got, wantPrev)
	}

	if got := c.ok("month"); !strings.HasPrefix(got, "Декабрь 2026 (идёт 19-й день из 31)\n\n  Тренировки   6\n") {
		t.Errorf("month:\n%s", got)
	}
	if got := c.ok("m", "-d", "01.11"); got != "Ноябрь 2026\n\nЗаписей нет.\n" {
		t.Errorf("empty month: %q", got)
	}

	if got := c.fail("week", "-d", "2026-12-21"); !strings.Contains(got, "ещё не начался") {
		t.Errorf("future week: %q", got)
	}
	if got := c.fail("month", "--date", "01.13"); !strings.Contains(got, "не понимаю дату") {
		t.Errorf("bad date: %q", got)
	}
}

func TestFormatRange(t *testing.T) {
	today := workout.Date{Year: 2026, Month: time.December, Day: 19}
	d := func(y int, m time.Month, day int) workout.Date { return workout.Date{Year: y, Month: m, Day: day} }

	tests := []struct {
		from, to workout.Date
		want     string
	}{
		{d(2026, 12, 14), d(2026, 12, 14), "14 декабря"},
		{d(2026, 12, 14), d(2026, 12, 20), "14–20 декабря"},
		{d(2026, 11, 30), d(2026, 12, 6), "30 ноября – 6 декабря"},
		{d(2025, 11, 24), d(2025, 11, 30), "24–30 ноября 2025"},
		{d(2025, 12, 29), d(2026, 1, 4), "29 декабря 2025 – 4 января 2026"},
	}
	for _, tt := range tests {
		if got := formatRange(stats.Period{From: tt.from, To: tt.to}, today); got != tt.want {
			t.Errorf("formatRange(%v–%v) = %q, want %q", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestSigned(t *testing.T) {
	for n, want := range map[int]string{5: "+5", -3: "−3", 0: "0"} {
		if got := signed(n); got != want {
			t.Errorf("signed(%d) = %q, want %q", n, got, want)
		}
	}
	if got := percent(0, 0); got != "" {
		t.Errorf("percent(0, 0) = %q, want empty", got)
	}
}

func TestTypoHint(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "-d", "вчера", "махи", "16", "5x20")

	want := "Записано: мхаи, 16 кг, 10 — 10 повторов, объём 160 кг\n" +
		"Новое упражнение «мхаи» похоже на «махи». Если это опечатка: trainlog rename \"мхаи\" \"махи\"\n"
	if got := c.ok("add", "мхаи", "16", "10"); got != want {
		t.Errorf("typo:\n got  %q\n want %q", got, want)
	}

	// Known exercises and unrelated new ones get no hint.
	for _, args := range [][]string{
		{"add", "Махи", "16", "10"},
		{"add", "мхаи", "16", "10"},
		{"add", "планка", "60s"},
	} {
		if got := c.ok(args...); strings.Count(got, "\n") != 1 {
			t.Errorf("%v printed a hint:\n%s", args, got)
		}
	}
}

func TestExercisesAndRecords(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("exercises"); got != "Упражнений пока нет. Добавить: trainlog add махи 16 5x20\n" {
		t.Errorf("empty exercises: %q", got)
	}
	if got := c.ok("records"); got != "Записей пока нет. Добавить: trainlog add махи 16 5x20\n" {
		t.Errorf("empty records: %q", got)
	}

	for _, args := range [][]string{
		{"-d", "10.12", "махи", "16", "5x20"},
		{"-d", "12.12", "махи", "24", "25+20"},
		{"-d", "14.12", "планка", "60s+90s"},
		{"-d", "вчера", "отжимания", "20"},
	} {
		c.ok(append([]string{"add"}, args...)...)
	}

	wantExercises := "  отжимания   1 тренировка   последняя: вчера\n" +
		"  планка      1 тренировка   последняя: 14 декабря\n" +
		"  махи        2 тренировки   последняя: 12 декабря\n"
	if got := c.ok("ex"); got != wantExercises {
		t.Errorf("exercises:\n%s\nwant:\n%s", got, wantExercises)
	}

	wantMahi := "махи · 2 тренировки\n" +
		"  Подход                25 повторов    12 декабря\n" +
		"  Тренировка            100 повторов   10 декабря\n" +
		"  Вес                   24 кг          12 декабря\n" +
		"  Объём за тренировку   1600 кг        10 декабря\n"
	if got := c.ok("records", "Махи"); got != wantMahi {
		t.Errorf("records махи:\n%s\nwant:\n%s", got, wantMahi)
	}

	wantPlank := "планка · 1 тренировка\n" +
		"  Подход       1 мин 30 с   14 декабря\n" +
		"  Тренировка   2 мин 30 с   14 декабря\n"
	if got := c.ok("r", "планка"); got != wantPlank {
		t.Errorf("records планка:\n%s\nwant:\n%s", got, wantPlank)
	}

	if got := c.ok("records"); !strings.HasPrefix(got, "махи · 2 тренировки\n") || strings.Count(got, " · ") != 3 {
		t.Errorf("all records:\n%s", got)
	}

	if got := c.fail("records", "мхаи"); !strings.Contains(got, "«мхаи» не найдено; может быть, «махи»?") {
		t.Errorf("unknown exercise: %q", got)
	}
	if got := c.fail("records", "жим"); strings.Contains(got, "может быть") {
		t.Errorf("suggested something for an unrelated name: %q", got)
	}
}

func TestRename(t *testing.T) {
	c := newCLI(t)
	c.ok("add", "махи", "16", "5x20")
	c.ok("add", "свинг", "16", "10")
	c.ok("add", "свинг", "16", "15")
	c.ok("add", "гоблет", "присед", "16", "4x12")

	if got := c.ok("rename", "свинг", "махи"); got != "Объединено: свинг → махи, перенесено 2 записи\n" {
		t.Errorf("merge: %q", got)
	}
	if got := c.ok("rename", "гоблет присед", "присед с гирей"); got != "Переименовано: гоблет присед → присед с гирей\n" {
		t.Errorf("rename: %q", got)
	}
	if got := c.ok("exercises"); !strings.Contains(got, "присед с гирей") || strings.Contains(got, "свинг") {
		t.Errorf("exercises after rename:\n%s", got)
	}

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"rename", "махи"}, "нужно два названия"},
		{[]string{"rename", "a", "b", "c"}, "нужно два названия"},
		{[]string{"rename", "мхаи", "свинг"}, "«мхаи» не найдено; может быть, «махи»?"},
		{[]string{"rename", "махи", "16"}, "должны быть буквы"},
	}
	for _, tt := range tests {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want it to contain %q", tt.args, got, tt.want)
		}
	}
}

func TestExport(t *testing.T) {
	c := newCLI(t)
	dir := t.TempDir()
	t.Chdir(dir)

	c.ok("add", "-d", "10.12", "махи", "16,5", "2x20")
	c.ok("add", "-d", "12.12", "планка", "30s+45s")
	c.ok("add", "отжимания", "20")

	if got := c.ok("export"); got != "Выгружено 3 строки в trainlog-2026-12-19.csv\n" {
		t.Errorf("export: %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "trainlog-2026-12-19.csv"))
	if err != nil {
		t.Fatal(err)
	}
	want := "\uFEFFДата;Упражнение;Вес, кг;Подходы;Число подходов;Повторы;Время, с;Объём, кг;Заметка;Лёгкая\r\n" +
		"2026-12-10;махи;16,5;2x20;2;40;;660;;\r\n" +
		"2026-12-12;планка;;30s+45s;2;;75;;;\r\n" +
		"2026-12-19;отжимания;;20;1;20;;;;\r\n"
	if string(data) != want {
		t.Errorf("file:\n%q\nwant:\n%q", data, want)
	}

	// Exporting again overwrites the file and leaves no temporary files behind.
	c.ok("export", "--from", "11.12", "--to", "12.12", "-o", "trainlog-2026-12-19.csv")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory has %d files, want 1", len(entries))
	}
	data, _ = os.ReadFile(filepath.Join(dir, "trainlog-2026-12-19.csv"))
	if strings.Count(string(data), "\r\n") != 2 || !strings.Contains(string(data), "планка") {
		t.Errorf("filtered export:\n%s", data)
	}

	wantStdout := "date,exercise,weight_kg,set,reps,duration_s\n" +
		"2026-12-10,махи,16.5,1,20,\n" +
		"2026-12-10,махи,16.5,2,20,\n"
	if got := c.ok("export", "-o", "-", "--standard", "--per-set", "--to", "10.12"); got != wantStdout {
		t.Errorf("stdout export:\n%s\nwant:\n%s", got, wantStdout)
	}

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"export", "--from", "19.12", "--to", "10.12"}, "--from позже"},
		{[]string{"export", "--from", "вчерашний"}, "не понимаю дату"},
		{[]string{"export", "-o", filepath.Join(dir, "нет", "такой", "папки.csv")}, "не удалось создать файл"},
	}
	for _, tt := range tests {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want it to contain %q", tt.args, got, tt.want)
		}
	}
}

// seedIDs adds entries #1–#3 and returns the harness.
func seedIDs(t *testing.T) *cli {
	t.Helper()
	c := newCLI(t)
	c.ok("add", "-d", "вчера", "махи", "16", "5x20")
	c.ok("add", "мхаи", "16", "3x10")
	c.ok("add", "планка", "3x60s")
	return c
}

func TestIDs(t *testing.T) {
	c := seedIDs(t)
	want := "Сегодня, суббота, 19 декабря\n" +
		"\n" +
		"  #2   мхаи     16 кг   3×10      30 повторов   объём 480 кг\n" +
		"  #3   планка           3×1 мин   3 мин\n" +
		"\n" +
		"Итого: 2 упражнения, 30 повторов, объём 480 кг, время 3 мин\n" +
		"Серия: 2 дня подряд (рекорд)\n"
	if got := c.ok("today", "--ids"); got != want {
		t.Errorf("today --ids:\n%s\nwant:\n%s", got, want)
	}
	if got := c.ok("log", "--ids"); !strings.Contains(got, "  #1   махи   16 кг") {
		t.Errorf("log --ids:\n%s", got)
	}
}

func TestDelete(t *testing.T) {
	c := seedIDs(t)

	for _, answer := range []string{"н\n", "\n", "", "может быть\n"} {
		code, stdout, _ := c.runIn(answer, "delete", "1", "#3")
		if code != 0 || !strings.HasSuffix(stdout, "Отменено, ничего не удалено.\n") {
			t.Errorf("answer %q: exit %d, stdout:\n%s", answer, code, stdout)
		}
	}
	if got := c.ok("log"); !strings.Contains(got, "3 упражнения") {
		t.Fatalf("a declined delete removed entries:\n%s", got)
	}

	want := "Будут удалены:\n" +
		"  #1, вчера: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг\n" +
		"  #3, сегодня: планка, 3×1 мин — 3 мин\n" +
		"Удалить? [д/Н] Удалено: 2 записи\n"
	if code, got, stderr := c.runIn("Да\n", "delete", "1", "#3", "1"); code != 0 || got != want {
		t.Errorf("confirmed delete: exit %d, stderr %q\n%s\nwant:\n%s", code, stderr, got, want)
	}

	if got := c.ok("delete", "2", "--yes"); got != "Будет удалена:\n  #2, сегодня: мхаи, 16 кг, 3×10 — 30 повторов, объём 480 кг\nУдалено: 1 запись\n" {
		t.Errorf("delete --yes:\n%s", got)
	}
	if got := c.ok("log"); got != "За 7 дней записей нет.\n" {
		t.Errorf("log after deletes: %q", got)
	}
}

func TestDeleteChecksAllNumbersFirst(t *testing.T) {
	c := seedIDs(t)

	code, _, stderr := c.runIn("д\n", "delete", "1", "77")
	if code != 1 || !strings.Contains(stderr, "записи #77 нет") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if got := c.ok("log"); !strings.Contains(got, "махи") {
		t.Errorf("entry #1 was deleted despite the bad number:\n%s", got)
	}

	for _, args := range [][]string{{"delete"}, {"delete", "abc"}, {"delete", "0"}, {"delete", "-5"}} {
		c.fail(args...)
	}
}

func TestEdit(t *testing.T) {
	c := seedIDs(t)

	tests := []struct {
		args []string
		want string
	}{
		{
			[]string{"edit", "2", "махи", "16", "3x15"},
			"Было:  #2, сегодня: мхаи, 16 кг, 3×10 — 30 повторов, объём 480 кг\n" +
				"Стало: #2, сегодня: махи, 16 кг, 3×15 — 45 повторов, объём 720 кг\n",
		},
		{
			[]string{"edit", "#3", "--date", "вчера"},
			"Было:  #3, сегодня: планка, 3×1 мин — 3 мин\n" +
				"Стало: #3, вчера: планка, 3×1 мин — 3 мин\n",
		},
		{
			[]string{"edit", "3", "планка", "90s", "-d", "17.12"},
			"Было:  #3, вчера: планка, 3×1 мин — 3 мин\n" +
				"Стало: #3, 17 декабря: планка, 1 мин 30 с — 1 мин 30 с\n",
		},
	}
	for _, tt := range tests {
		if got := c.ok(tt.args...); got != tt.want {
			t.Errorf("%v:\n%s\nwant:\n%s", tt.args, got, tt.want)
		}
	}

	if got := c.ok("exercises"); strings.Contains(got, "мхаи") {
		t.Errorf("misspelled exercise survived the edit:\n%s", got)
	}

	errs := []struct {
		args []string
		want string
	}{
		{[]string{"edit"}, "укажите номер"},
		{[]string{"edit", "2"}, "укажите новую запись"},
		{[]string{"edit", "x", "махи", "10"}, "не номер записи"},
		{[]string{"edit", "99", "махи", "10"}, "записи #99 нет"},
		{[]string{"edit", "2", "махи", "5y20"}, "не понимаю подходы"},
		{[]string{"edit", "2", "--date", "2026-12-25"}, "будущую дату"},
	}
	for _, tt := range errs {
		if got := c.fail(tt.args...); !strings.Contains(got, tt.want) {
			t.Errorf("%v: %q, want it to contain %q", tt.args, got, tt.want)
		}
	}
}

func TestNotes(t *testing.T) {
	c := newCLI(t)

	if got := c.ok("add", "махи", "16", "5x20", "--note", "  тяжело,\nплохо спал "); got !=
		"Записано: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг\nЗаметка: тяжело, плохо спал\n" {
		t.Errorf("add with a note: %q", got)
	}
	c.ok("add", "отжимания", "20+18", "-m", "без паузы")
	c.ok("add", "планка", "3x60s")

	// The note stands under its entry and does not break the columns.
	want := "Сегодня, суббота, 19 декабря\n" +
		"\n" +
		"  махи        16 кг   5×20      100 повторов   объём 1600 кг\n" +
		"    ↳ тяжело, плохо спал\n" +
		"  отжимания           20+18     38 повторов\n" +
		"    ↳ без паузы\n" +
		"  планка              3×1 мин   3 мин\n" +
		"\n" +
		"Итого: 3 упражнения, 138 повторов, объём 1600 кг, время 3 мин\n"
	if got := c.ok("today"); got != want {
		t.Errorf("today:\n%s\nwant:\n%s", got, want)
	}
	if got := c.ok("log", "--ids"); !strings.Contains(got, "    ↳ тяжело, плохо спал\n") {
		t.Errorf("log lost the note:\n%s", got)
	}

	// Editing the entry keeps its note; --note replaces it; "" removes it.
	c.ok("edit", "1", "махи", "16", "5x25")
	if got := c.ok("today"); !strings.Contains(got, "5×25") || !strings.Contains(got, "↳ тяжело, плохо спал") {
		t.Errorf("edit dropped the note:\n%s", got)
	}
	c.ok("edit", "1", "--note", "техника хромала")
	if got := c.ok("today"); !strings.Contains(got, "↳ техника хромала") || strings.Contains(got, "плохо спал") {
		t.Errorf("edit --note:\n%s", got)
	}
	c.ok("edit", "1", "--note", "")
	c.ok("edit", "2", "-m", "последняя")
	if got := c.ok("today"); strings.Contains(got, "техника") || !strings.Contains(got, "↳ последняя") {
		t.Errorf("edit --note \"\":\n%s", got)
	}

	if got := c.fail("add", "махи", "16", "5x20", "--note", strings.Repeat("я", 201)); !strings.Contains(got, "заметка длиннее 200") {
		t.Errorf("long note: %q", got)
	}
	if got := c.fail("edit", "1", "--note", strings.Repeat("я", 201)); !strings.Contains(got, "заметка длиннее 200") {
		t.Errorf("long note on edit: %q", got)
	}
}

func TestBackup(t *testing.T) {
	c := seedIDs(t)
	db := c.app.getenv(dbEnv)

	got := c.ok("backup")
	wantPath := filepath.Join(filepath.Dir(db), "backups", "trainlog-2026-12-19-180000.db")
	if got != "Резервная копия сохранена: "+wantPath+"\n" {
		t.Errorf("backup: %q", got)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatal(err)
	}
	if got := c.ok("--db", wantPath, "log"); !strings.Contains(got, "3 упражнения") {
		t.Errorf("backup does not contain the entries:\n%s", got)
	}

	custom := filepath.Join(t.TempDir(), "копия.db")
	c.ok("backup", "-o", custom)
	if got := c.fail("backup", "-o", custom); !strings.Contains(got, "уже существует") {
		t.Errorf("overwrite: %q", got)
	}
}

func TestCompletion(t *testing.T) {
	c := seedIDs(t)

	got := c.ok("__complete", "records", "")
	if !strings.HasPrefix(got, "махи\nмхаи\nпланка\n:4\n") {
		t.Errorf("records completion:\n%s", got)
	}
	if got := c.ok("__complete", "rename", "махи", ""); !strings.HasPrefix(got, "махи\n") {
		t.Errorf("rename target completion:\n%s", got)
	}
	if got := c.ok("__complete", "rename", "a", "b", ""); !strings.HasPrefix(got, ":4\n") {
		t.Errorf("completion past the last argument:\n%s", got)
	}

	if got := c.ok("completion", "powershell"); !strings.Contains(got, "Register-ArgumentCompleter") {
		t.Errorf("powershell script looks wrong:\n%.200s", got)
	}
	if got := c.ok("help", "completion", "powershell"); !strings.Contains(got, "notepad $PROFILE") {
		t.Errorf("powershell help is not localized:\n%s", got)
	}
}

func TestStreakLine(t *testing.T) {
	tests := []struct {
		in   stats.Streak
		want string
	}{
		{stats.Streak{}, ""},
		{stats.Streak{Current: 1, Longest: 1, Today: true}, ""},
		{stats.Streak{Current: 2, Longest: 2, Today: true}, "Серия: 2 дня подряд (рекорд)"},
		{stats.Streak{Current: 5, Longest: 12, Today: true}, "Серия: 5 дней подряд (лучшая: 12)"},
		{stats.Streak{Current: 21, Longest: 21}, "Серия: 21 день подряд (рекорд) — сегодня её можно продолжить"},
		{stats.Streak{Current: 3, Longest: 4}, "Серия: 3 дня подряд (лучшая: 4) — сегодня её можно продолжить"},
	}
	for _, tt := range tests {
		if got := streakLine(tt.in); got != tt.want {
			t.Errorf("streakLine(%+v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestStreaksInCommands(t *testing.T) {
	c := newCLI(t)
	c.env[hintsEnv] = "off" // this test is about the streak, not about rest days
	for _, day := range []string{"15.12", "16.12", "17.12", "18.12"} {
		c.ok("add", "-d", day, "махи", "16", "5x20")
	}

	// Four days in a row up to yesterday: the run is alive, today is not done.
	want := "Сегодня записей нет.\nДобавить: trainlog add махи 16 5x20\n" +
		"Серия: 4 дня подряд (рекорд) — сегодня её можно продолжить\n"
	if got := c.ok("today"); got != want {
		t.Errorf("today before the workout:\n%s\nwant:\n%s", got, want)
	}

	// A past day shows no streak: it is about now.
	if got := c.ok("today", "-d", "16.12"); strings.Contains(got, "Серия") {
		t.Errorf("a past day shows a streak:\n%s", got)
	}

	c.ok("add", "махи", "16", "5x20")
	if got := c.ok("today"); !strings.HasSuffix(got, "Серия: 5 дней подряд (рекорд)\n") {
		t.Errorf("today after the workout:\n%s", got)
	}
	if got := c.ok("week"); !strings.HasSuffix(got, "\nСерия: 5 дней подряд (рекорд)\n") {
		t.Errorf("week:\n%s", got)
	}
	if got := c.ok("month"); !strings.HasSuffix(got, "\nСерия: 5 дней подряд (рекорд)\n") {
		t.Errorf("month:\n%s", got)
	}
	// Another week or month is a report on the past, with no streak.
	if got := c.ok("week", "-d", "10.12"); strings.Contains(got, "Серия") {
		t.Errorf("past week shows a streak:\n%s", got)
	}

	// A gap breaks the run and the line goes away until a new one grows.
	c.ok("undo")
	c.ok("delete", "-y", "4")
	if got := c.ok("today"); strings.Contains(got, "Серия") {
		t.Errorf("a broken run still shows:\n%s", got)
	}
}

func TestTrends(t *testing.T) {
	c := newCLI(t)

	// One week of data is not a trend yet.
	c.ok("add", "-d", "17.12", "махи", "16", "5x20")
	if got := c.ok("week"); strings.Contains(got, "Динамика") {
		t.Errorf("a trend from one week:\n%s", got)
	}
	if got := c.ok("records"); strings.Contains(got, "Динамика") {
		t.Errorf("a trend in records from one week:\n%s", got)
	}

	// The 8 weeks start on 26.10 and end with the current one (14–20.12).
	// 20.10 lies before the window and must not show.
	c.ok("add", "-d", "20.10", "махи", "16", "5x20")
	c.ok("add", "-d", "24.11", "махи", "16", "5x40")
	c.ok("add", "-d", "08.12", "махи", "16", "5x10")
	c.ok("add", "-d", "08.12", "планка", "4x60s")
	c.ok("add", "-d", "10.12", "планка", "2x60s")
	c.ok("add", "-d", "16.12", "планка", "60s")

	wantWeek := "\nДинамика за 8 недель (новее справа)\n" +
		"  Тренировки   ▁▁▁▁▅▁██\n" +
		"  Повторы      ▁▁▁▁█▁▃▅\n" +
		"  Объём        ▁▁▁▁█▁▃▅\n" +
		"  Время        ▁▁▁▁▁▁█▃\n"
	if got := c.ok("week"); !strings.HasSuffix(got, wantWeek) {
		t.Errorf("week:\n%s\nwant the end:%s", got, wantWeek)
	}

	// Six months, July to December: one day in October, one in November and
	// four in December.
	wantMonth := "\nДинамика за 6 месяцев (новее справа)\n" +
		"  Тренировки   ▁▁▁▃▃█\n"
	if got := c.ok("month"); !strings.Contains(got, wantMonth) {
		t.Errorf("month:\n%s\nwant it to contain:%s", got, wantMonth)
	}

	// Records: weekly repetitions of махи and weekly time of планка.
	records := c.ok("records")
	for _, want := range []string{
		"  Динамика              ▁▁▁▁█▁▃▅       повторы по неделям, 8 недель\n",
		"  Динамика     ▁▁▁▁▁▁█▃   время по неделям, 8 недель\n",
	} {
		if !strings.Contains(records, want) {
			t.Errorf("records:\n%s\nwant it to contain:\n%s", records, want)
		}
	}
}

func TestStreakAfterTrend(t *testing.T) {
	c := newCLI(t)
	// Two weeks with training and a run of two days ending today.
	c.ok("add", "-d", "10.12", "махи", "16", "5x20")
	c.ok("add", "-d", "18.12", "махи", "16", "5x20")
	c.ok("add", "махи", "16", "5x20")

	want := "\nДинамика за 8 недель (новее справа)\n" +
		"  Тренировки   ▁▁▁▁▁▁▅█\n" +
		"  Повторы      ▁▁▁▁▁▁▅█\n" +
		"  Объём        ▁▁▁▁▁▁▅█\n" +
		"\n" +
		"Серия: 2 дня подряд (рекорд)\n"
	if got := c.ok("week"); !strings.HasSuffix(got, want) {
		t.Errorf("week:\n%s\nwant the end:%s", got, want)
	}
}
