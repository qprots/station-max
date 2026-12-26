package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

const (
	bold   = "1"
	dim    = "2"
	red    = "31"
	green  = "32"
	yellow = "33"
	cyan   = "36"
)

var errInterrupted = errors.New("прервано пользователем")

// prompter talks to the user. On a terminal it draws menus and spinners; with
// redirected input or output it falls back to plain numbered questions.
type prompter struct {
	ctx   context.Context
	in    *bufio.Reader
	out   io.Writer
	tty   bool
	color bool
}

func newPrompter(in io.Reader, out io.Writer) *prompter {
	return &prompter{ctx: context.Background(), in: bufio.NewReader(in), out: out}
}

func newTerminal(ctx context.Context) *prompter {
	p := newPrompter(os.Stdin, os.Stdout)
	p.ctx = ctx
	p.tty = term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) &&
		os.Getenv("TERM") != "dumb" && enableANSI()
	p.color = p.tty && os.Getenv("NO_COLOR") == ""
	return p
}

func (p *prompter) paint(code, text string) string {
	if !p.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (p *prompter) println(text string) { fmt.Fprintln(p.out, text) }

func (p *prompter) info(format string, args ...any) {
	p.println("  " + p.paint(cyan, "->") + " " + fmt.Sprintf(format, args...))
}

func (p *prompter) warn(format string, args ...any) {
	p.println("  " + p.paint(yellow, "! "+fmt.Sprintf(format, args...)))
}

func (p *prompter) detail(text string) {
	p.println(p.paint(dim, "     "+strings.ReplaceAll(text, "\n", "\n     ")))
}

func (p *prompter) step(n, total int, title string) {
	bar := p.paint(green, strings.Repeat("━━", n)) + p.paint(dim, strings.Repeat("━━", total-n))
	fmt.Fprintf(p.out, "\n%s %s\n", bar, p.paint(bold, fmt.Sprintf("[%d/%d] %s", n, total, title)))
}

// ---------------------------------------------------------------------------
// Spinner

type spinner struct {
	p    *prompter
	mu   sync.Mutex
	text string
	quit chan struct{}
	done chan struct{}
}

func (p *prompter) spin(text string) *spinner {
	s := &spinner{p: p, text: text, quit: make(chan struct{}), done: make(chan struct{})}
	if !p.tty {
		p.info("%s", text)
		close(s.done)
		return s
	}
	go func() {
		defer close(s.done)
		start := time.Now()
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for frame := 0; ; frame++ {
			s.mu.Lock()
			line := s.text
			s.mu.Unlock()
			line = p.fit(fmt.Sprintf("%s (%dс)", line, int(time.Since(start).Seconds())), 4)
			fmt.Fprintf(p.out, "\r\x1b[2K  %s %s", p.paint(cyan, string(`|/-\`[frame%4])), line)
			select {
			case <-s.quit:
				fmt.Fprint(p.out, "\r\x1b[2K")
				return
			case <-ticker.C:
			}
		}
	}()
	return s
}

// set changes the message without restarting the timer.
func (s *spinner) set(text string) {
	s.mu.Lock()
	changed := s.text != text
	s.text = text
	s.mu.Unlock()
	if changed && !s.p.tty {
		s.p.info("%s", text)
	}
}

// clear removes the spinner from the screen.
func (s *spinner) clear() {
	close(s.quit)
	<-s.done
}

// finish replaces the spinner with the result of the operation.
func (s *spinner) finish(err error) {
	s.clear()
	if !s.p.tty {
		return
	}
	mark := s.p.paint(green, "√")
	if err != nil {
		mark = s.p.paint(red, "×")
	}
	s.p.println("  " + mark + " " + s.text)
}

// task shows a spinner while run works.
func (p *prompter) task(title string, run func() error) error {
	s := p.spin(title)
	err := run()
	s.finish(err)
	return err
}

// ---------------------------------------------------------------------------
// Questions

// line reads one line and gives up as soon as the context is cancelled: a
// blocked terminal read cannot be interrupted, so it is left behind.
func (p *prompter) line() (string, error) {
	type result struct {
		text string
		err  error
	}
	read := make(chan result, 1)
	go func() {
		text, err := p.in.ReadString('\n')
		read <- result{text, err}
	}()
	select {
	case <-p.ctx.Done():
		return "", errInterrupted
	case r := <-read:
		if r.err != nil && (r.text == "" || !errors.Is(r.err, io.EOF)) {
			return "", fmt.Errorf("ввод прерван: %w", r.err)
		}
		return strings.TrimSpace(r.text), nil
	}
}

func (p *prompter) ask(question, fallback string) (string, error) {
	prompt := p.paint(green, "?") + " " + p.paint(bold, question)
	if fallback != "" {
		prompt += " " + p.paint(dim, "["+fallback+"]")
	}
	fmt.Fprint(p.out, prompt+": ")
	answer, err := p.line()
	if err != nil {
		return "", err
	}
	// Windows "Copy as path" wraps paths in quotes.
	if answer = strings.Trim(answer, `"`); answer == "" {
		return fallback, nil
	}
	return answer, nil
}

func (p *prompter) askRequired(question, fallback string) (string, error) {
	for {
		answer, err := p.ask(question, fallback)
		if err != nil || answer != "" {
			return answer, err
		}
	}
}

// confirm wants a typed answer: it guards irreversible actions, which a stray
// Enter must not start.
func (p *prompter) confirm(question string) (bool, error) {
	for {
		answer, err := p.ask(question+" (да/нет)", "")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "да", "д", "yes", "y":
			return true, nil
		case "нет", "н", "no", "n":
			return false, nil
		}
	}
}

func (p *prompter) choose(title string, options ...string) (int, error) {
	if p.tty {
		p.println(p.paint(green, "?") + " " + p.paint(bold, title) + " " + p.paint(dim, "(стрелки и Enter)"))
		state, err := term.MakeRaw(int(os.Stdin.Fd()))
		if err == nil {
			defer term.Restore(int(os.Stdin.Fd()), state)
			return p.menu(options)
		}
	} else {
		p.println(title)
	}
	for i, option := range options {
		fmt.Fprintf(p.out, "  %d) %s\n", i+1, option)
	}
	for {
		answer, err := p.ask("Номер", "1")
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}

// menu runs in raw mode, so lines end with \r\n and Ctrl+C arrives as a byte.
func (p *prompter) menu(options []string) (int, error) {
	selected := 0
	draw := func() {
		for i, option := range options {
			line := p.fit(fmt.Sprintf("%d. %s", i+1, option), 4)
			if i == selected {
				line = p.paint(cyan, "> "+line)
			} else {
				line = "  " + line
			}
			fmt.Fprintf(p.out, "\r\x1b[2K  %s\r\n", line)
		}
	}
	fmt.Fprint(p.out, "\x1b[?25l")
	defer fmt.Fprint(p.out, "\x1b[?25h")
	draw()
	for {
		key, err := readKey(p.in)
		if err != nil {
			return 0, fmt.Errorf("ввод прерван: %w", err)
		}
		switch {
		case key == "up":
			selected = (selected + len(options) - 1) % len(options)
		case key == "down":
			selected = (selected + 1) % len(options)
		case key == "interrupt":
			return 0, errInterrupted
		case key == "enter":
			// Leave only the chosen line on the screen.
			fmt.Fprintf(p.out, "\x1b[%dA\r\x1b[J  %s\r\n", len(options), p.paint(cyan, "> "+p.fit(options[selected], 4)))
			return selected, nil
		case len(key) == 1 && key[0] >= '1' && int(key[0]-'1') < len(options):
			selected = int(key[0] - '1')
		default:
			continue
		}
		fmt.Fprintf(p.out, "\x1b[%dA", len(options))
		draw()
	}
}

func readKey(in *bufio.Reader) (string, error) {
	b, err := in.ReadByte()
	if err != nil {
		return "", err
	}
	switch b {
	case '\r', '\n':
		return "enter", nil
	case 3:
		return "interrupt", nil
	case 0x1b:
		// An arrow key comes as one chunk; a lone Esc has nothing after it.
		if in.Buffered() < 2 {
			return "escape", nil
		}
		if next, _ := in.ReadByte(); next != '[' && next != 'O' {
			return "escape", nil
		}
		switch final, _ := in.ReadByte(); final {
		case 'A':
			return "up", nil
		case 'B':
			return "down", nil
		}
		return "escape", nil
	}
	return string(rune(b)), nil
}

// fit cuts text to one terminal line: redrawing relies on lines not wrapping.
func (p *prompter) fit(text string, margin int) string {
	width := 80
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		width = w
	}
	limit := max(width-margin-1, 10)
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit-3]) + "..."
	}
	return text
}
