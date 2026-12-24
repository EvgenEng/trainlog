package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/timer"
	"github.com/EvgenEng/trainlog/internal/workout"
)

const (
	// defaultTick is how often the countdown is redrawn. It is shorter than
	// a second so that the display changes right when a second is over.
	defaultTick = 200 * time.Millisecond
	// barWidth is the number of cells of the progress bar.
	barWidth = 20
	// nameWidth makes the names of the phases occupy the same width.
	nameWidth = 14
	// maxTotal limits the whole plan of one timer.
	maxTotal = 12 * time.Hour
)

func newTimerCmd(s *session) *cobra.Command {
	var rest string
	var rounds int
	var silent bool

	cmd := &cobra.Command{
		Use:   "timer <время>",
		Short: "Таймер отдыха: обратный отсчёт со звуковым сигналом",
		Long: `Отсчитывает время назад и подаёт сигнал в конце. Команда остаётся запущенной,
пока идёт отсчёт, и занимает окно терминала; записывать подходы можно в другом
окне. Ctrl+C останавливает таймер.

Время можно писать так: 90, 90s, 1m30s, 1:30, 2мин.

С --rounds и --rest получается интервальная тренировка: работа, отдых, работа,
отдых и так далее, после последней работы отдыха нет.`,
		Example: `  trainlog timer 90s
  trainlog timer 1:30
  trainlog timer 40s --rest 20s --rounds 5`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return errors.New("укажите время: trainlog timer 90s")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			work, err := timer.ParseLength(args[0])
			if err != nil {
				return err
			}
			var restLength time.Duration
			if rest != "" {
				if restLength, err = timer.ParseLength(rest); err != nil {
					return fmt.Errorf("--rest: %w", err)
				}
			}
			if rounds < 1 || rounds > timer.MaxRounds {
				return fmt.Errorf("--rounds: число раундов от 1 до %d", timer.MaxRounds)
			}

			phases := timer.Plan(work, restLength, rounds)
			if total := timer.Total(phases); total > maxTotal {
				return fmt.Errorf("весь таймер длится %s, это больше допустимых %s", workout.FormatDuration(total), maxTotal)
			}

			out := cmd.OutOrStdout()
			if rounds > 1 || restLength > 0 {
				if _, err := fmt.Fprintln(out, planLine(work, restLength, rounds, timer.Total(phases))); err != nil {
					return err
				}
			}
			return s.countdown(cmd.Context(), out, phases, !silent)
		},
	}
	cmd.Flags().Var(namedString{&rest, "время"}, "rest", "отдых между раундами: 20s, 0:20")
	cmd.Flags().IntVar(&rounds, "rounds", 1, "число раундов работы")
	cmd.Flags().BoolVar(&silent, "silent", false, "без звукового сигнала")
	return cmd
}

// planLine describes the plan of an interval timer in one line.
func planLine(work, rest time.Duration, rounds int, total time.Duration) string {
	line := fmt.Sprintf("Таймер: %s по %s", countOf(rounds, "раунд", "раунда", "раундов"), workout.FormatDuration(work))
	if rest > 0 {
		line += ", отдых " + workout.FormatDuration(rest)
	}
	return line + ", всего " + workout.FormatDuration(total)
}

// countdown runs the phases and shows them on out. Stopping with Ctrl+C is not
// an error: the user asked for it, and whatever was recorded stays recorded.
func (s *session) countdown(ctx context.Context, out io.Writer, phases []timer.Phase, sound bool) error {
	tick := s.tick
	if tick <= 0 {
		tick = defaultTick
	}
	display := &termDisplay{w: out, tty: isTerminal(out), sound: sound}

	err := timer.Run(ctx, phases, display, tick)
	switch {
	case errors.Is(err, context.Canceled):
		display.abort()
		_, err = fmt.Fprintln(out, "Таймер остановлен.")
		return err
	case err != nil:
		return err
	case !display.tty:
		_, err = fmt.Fprintln(out, "Готово.")
		return err
	}
	return nil
}

// isTerminal reports whether w is a console. Only there can a line be redrawn
// in place and a beep be heard; into a file or a pipe the countdown prints
// one line per phase instead.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// termDisplay is the timer.Display of the command line.
type termDisplay struct {
	w     io.Writer
	tty   bool
	sound bool

	drawn int    // width of the line on the screen now, in characters
	phase string // the last phase announced, for the plain mode
}

func (d *termDisplay) Tick(p timer.Phase, left time.Duration) {
	if !d.tty {
		if p.Name != d.phase {
			d.phase = p.Name
			fmt.Fprintf(d.w, "%s: %s\n", p.Name, workout.FormatDuration(p.Length))
		}
		return
	}
	d.draw(fmt.Sprintf("%-*s %s  %s", nameWidth, p.Name, timer.Clock(left), timer.Bar(left, p.Length, barWidth)))
}

func (d *termDisplay) End(p timer.Phase, final bool) {
	if !d.tty {
		return
	}
	d.draw(fmt.Sprintf("%-*s готово", nameWidth, p.Name))
	fmt.Fprintln(d.w)
	d.drawn = 0

	beeps := 1
	if final {
		beeps = 3
	}
	d.beep(beeps)
}

// abort ends the line that is being redrawn, so the next output starts clean.
func (d *termDisplay) abort() {
	if d.tty && d.drawn > 0 {
		fmt.Fprintln(d.w)
		d.drawn = 0
	}
}

// draw puts line on the current screen line, replacing what was there.
func (d *termDisplay) draw(line string) {
	n := utf8.RuneCountInString(line)
	pad := strings.Repeat(" ", max(d.drawn-n, 0))
	fmt.Fprintf(d.w, "\r%s%s", line, pad)
	d.drawn = n
}

// beep rings the terminal bell n times, a short pause apart.
func (d *termDisplay) beep(n int) {
	if !d.sound {
		return
	}
	for i := range n {
		if i > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		fmt.Fprint(d.w, "\a")
	}
}
