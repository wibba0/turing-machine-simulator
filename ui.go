package main

import (
	"fmt"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Styling (ANSI escape codes; disabled with -plain or when output is not a terminal)

type style struct{ on bool }

var st style

func (s style) wrap(code, txt string) string {
	if !s.on {
		return txt
	}
	return "\x1b[" + code + "m" + txt + "\x1b[0m"
}

func bold(x string) string    { return st.wrap("1", x) }
func dim(x string) string     { return st.wrap("2", x) }
func red(x string) string     { return st.wrap("1;31", x) }
func green(x string) string   { return st.wrap("1;32", x) }
func yellow(x string) string  { return st.wrap("33", x) }
func cyan(x string) string    { return st.wrap("36", x) }
func inverse(x string) string { return st.wrap("1;7", x) }

// Autoplay speeds (delay between clock cycles).
var speeds = []time.Duration{
	1200 * time.Millisecond,
	700 * time.Millisecond,
	400 * time.Millisecond,
	200 * time.Millisecond,
	80 * time.Millisecond,
}

// ---------------------------------------------------------------------------
// Shared printers (also used by batch mode)

func quoteInput(w string) string {
	if w == "" {
		return "ε (empty string)"
	}
	return `"` + w + `"`
}

func printDefinition(m *Machine) {
	fmt.Println(bold("Formal definition") + dim("   M = (Q, Σ, Γ, δ, q0, q_accept, q_reject)"))
	fmt.Printf("  Q        = %s\n", StateSet(m.States))
	fmt.Printf("  Σ        = %s\n", SetString(m.Input))
	fmt.Printf("  Γ        = %s   (%c is the blank)\n", SetString(m.Tape), Blank)
	fmt.Printf("  δ        : Q' × Γ → Q × Γ × {L, R}  (%d rules, total and deterministic; Q' = Q minus halting states)\n", len(m.Rules))
	fmt.Printf("  q0       = %s\n", m.Start)
	fmt.Printf("  q_accept = %s\n", m.Accept)
	fmt.Printf("  q_reject = %s\n", m.Reject)
	fmt.Printf("  L(M)     = L(%s)\n", m.Regex)
}

// printTable prints δ. last (the rule just applied) and next (the rule about
// to fire) are highlighted when non-nil.
func printTable(m *Machine, last, next *Transition) {
	fmt.Println(bold("Transition function δ"))
	fmt.Printf("  %-10s %-4s │ %-10s %-5s %-4s\n", "State", "Read", "Next", "Write", "Move")
	fmt.Println("  " + strings.Repeat("─", 16) + "┼" + strings.Repeat("─", 24))
	for _, t := range m.SortedRules() {
		line := fmt.Sprintf("  %-10s %-4c │ %-10s %-5c %-4s", t.From, t.Read, t.To, t.Write, t.Move)
		switch {
		case last != nil && *last == t:
			line = yellow(bold(line + " ◀ last applied"))
		case next != nil && *next == t:
			line = cyan(line + " ▶ next")
		}
		fmt.Println(line)
	}
}

func printInputRules(m *Machine) {
	fmt.Println(bold("Input rules"))
	fmt.Printf("  • Allowed symbols (Σ): %s   — the blank %c is reserved and cannot be typed\n", SetString(m.Input), Blank)
	fmt.Printf("  • Length: 0 to %d symbols. Type \"\" or ε for the empty string.\n", MaxInputLen)
	fmt.Printf("  • Start: state %s, head on cell 0 (the first input symbol), every other cell blank\n", m.Start)
	fmt.Printf("  • Limits: %d steps, %d tape cells. Press Enter on an empty line to go back to the machine list.\n", MaxSteps, MaxTapeLen)
}

const tapeWindow = 21 // cells shown at once

// printTape draws the cells around the head, the head marker and the cell numbers.
func printTape(c Config) {
	start := c.Head - tapeWindow/2
	if start < 0 {
		start = 0
	}
	end := start + tapeWindow
	if end > len(c.Tape) {
		end = len(c.Tape)
		start = end - tapeWindow
		if start < 0 {
			start = 0
		}
	}
	left, right := "  ", ""
	if start > 0 {
		left = "… "
	}
	if end < len(c.Tape) {
		right = "  …"
	}
	// Every cell is 4 columns wide with its symbol in column 2, so the three rows line up.
	var tape, head, idx strings.Builder
	for i := start; i < end; i++ {
		sym := string(c.Tape[i])
		if i == c.Head {
			tape.WriteString(" " + inverse("["+sym+"]"))
			head.WriteString("  ▲ ")
		} else {
			tape.WriteString("  " + sym + " ")
			head.WriteString("    ")
		}
		idx.WriteString(fmt.Sprintf("%3d ", i))
	}
	fmt.Printf("  Tape  %s%s%s\n", left, tape.String(), right)
	fmt.Printf("  Head    %s\n", cyan(head.String()))
	fmt.Printf("  Cell    %s\n", dim(idx.String()))
	fmt.Printf("  %s\n", dim(fmt.Sprintf("head position = %d   tape length = %d (max %d)", c.Head, len(c.Tape), MaxTapeLen)))
}

func resultLine(s *Sim) string {
	w := quoteInput(s.Input)
	switch s.Status {
	case Accepted:
		return green(fmt.Sprintf("✔ ACCEPT after %d steps — %s is in L(%s)", s.Cfg.Step, w, s.M.Regex))
	case Rejected:
		return red(fmt.Sprintf("✘ REJECT after %d steps — %s is not in L(%s)", s.Cfg.Step, w, s.M.Regex))
	case StepLimit:
		return yellow(fmt.Sprintf("■ HALTED: step limit of %d reached (possible infinite loop)", MaxSteps))
	case TapeLimit:
		return yellow(fmt.Sprintf("■ HALTED: tape limit of %d cells reached", MaxTapeLen))
	}
	return ""
}

// ---------------------------------------------------------------------------
// Interactive application

type action int

const (
	actNewInput action = iota
	actMenu
	actQuit
)

// App is the interactive CLI.
type App struct {
	t         *Terminal
	ms        []*Machine
	fancy     bool // clear the screen between frames
	speed     int  // index into speeds
	showTable bool
}

func (a *App) clear() {
	if a.fancy {
		fmt.Print("\x1b[H\x1b[2J")
	} else {
		fmt.Println()
		fmt.Println(dim(strings.Repeat("─", 72)))
	}
}

// Run shows the machine menu until the user quits.
func (a *App) Run() {
	for {
		m := a.chooseMachine()
		if m == nil {
			return
		}
		if !a.machineScreen(m) {
			return
		}
	}
}

func (a *App) chooseMachine() *Machine {
	msg := ""
	for {
		a.clear()
		fmt.Println(bold("Interactive Turing Machine Simulator"))
		fmt.Println(dim("Deterministic single-tape Turing Machines that decide regular languages"))
		fmt.Println()
		for i, m := range a.ms {
			fmt.Printf("  %s  %-34s %s\n", cyan(fmt.Sprint(i+1)), m.Name, dim("regex: "+m.Regex))
		}
		fmt.Printf("  %s  %s\n", cyan("h"), "help and keyboard controls")
		fmt.Printf("  %s  %s\n", cyan("q"), "quit")
		if msg != "" {
			fmt.Println("\n" + yellow(msg))
			msg = ""
		}
		var prompt string
		if a.t.Raw {
			prompt = fmt.Sprintf("\nPress 1-%d to pick a machine: ", len(a.ms))
		} else {
			prompt = fmt.Sprintf("\nType 1-%d then Enter: ", len(a.ms))
		}
		k := a.t.Command(prompt)
		switch {
		case k.Code == KeyInterrupt || k.Code == KeyEOF || k.Code == KeyEsc || k.Is('q', 'Q'):
			return nil
		case k.Is('h', 'H', '?'):
			a.help()
		case k.Code == KeyRune && k.Rune >= '1' && int(k.Rune-'1') < len(a.ms):
			return a.ms[k.Rune-'1']
		default:
			msg = fmt.Sprintf("Pick a number from 1 to %d, h for help, or q to quit.", len(a.ms))
		}
	}
}

// machineScreen shows the definition and reads input strings. It returns
// false when the user wants to quit the program.
func (a *App) machineScreen(m *Machine) bool {
	msg := ""
	for {
		a.clear()
		fmt.Printf("%s  %s\n", bold(m.Name), dim("regex: "+m.Regex))
		fmt.Println(dim(m.Description))
		fmt.Println()
		printDefinition(m)
		fmt.Println()
		printTable(m, nil, nil)
		fmt.Println()
		printInputRules(m)
		if msg != "" {
			fmt.Println("\n" + red("✘ "+msg))
			msg = ""
		}
		fmt.Println()
		a.t.Drain()
		line, ok := a.t.ReadLine(bold("Input string> "))
		if !ok {
			return false
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return true
		}
		if line == `""` || line == "ε" {
			line = ""
		}
		s, err := NewSim(m, line)
		if err != nil {
			msg = err.Error()
			continue
		}
		switch a.session(s) {
		case actQuit:
			return false
		case actMenu:
			return true
		}
	}
}

// session is the step-by-step view of one run.
func (a *App) session(s *Sim) action {
	playing := false
	msg := ""
	for {
		a.renderSession(s, playing, msg)
		msg = ""

		if playing {
			if k, got := a.t.Poll(speeds[a.speed]); got {
				playing = false
				switch {
				case k.Code == KeyInterrupt || k.Code == KeyEOF:
					return actQuit
				case k.Code == KeyUp || k.Is('+', '='):
					a.speed = min(a.speed+1, len(speeds)-1)
					playing = true
				case k.Code == KeyDown || k.Is('-', '_'):
					a.speed = max(a.speed-1, 0)
					playing = true
				default:
					msg = "Paused."
					time.Sleep(30 * time.Millisecond) // let the rest of a typed line arrive...
					a.t.Drain()                       // ...and discard it
				}
				continue
			}
			s.Step()
			if s.Halted() {
				playing = false
			}
			continue
		}

		prompt := ""
		if !a.t.Raw {
			prompt = bold("command> ")
		}
		k := a.t.Command(prompt)
		halted := "The machine has halted. Press b/← to step back, 0 to reset, or i for a new input."
		switch {
		case k.Code == KeyInterrupt || k.Code == KeyEOF || k.Is('q', 'Q'):
			return actQuit
		case k.Code == KeyEnter || k.Code == KeyRight || k.Is('n', 'N', 's', 'S'):
			if s.Halted() {
				msg = halted
			} else {
				s.Step()
			}
		case k.Code == KeyLeft || k.Is('b', 'B'):
			if !s.Back() {
				msg = "Already at step 0 (the initial configuration)."
			}
		case k.Is(' ', 'p', 'P'):
			if s.Halted() {
				msg = halted
			} else {
				playing = true
			}
		case k.Is('r', 'R', 'e', 'E'):
			if s.Halted() {
				msg = halted
			} else {
				s.Run()
			}
		case k.Is('0', 'z', 'Z'):
			for s.Back() {
			}
			msg = "Reset to step 0."
		case k.Code == KeyUp || k.Is('+', '='):
			a.speed = min(a.speed+1, len(speeds)-1)
			msg = fmt.Sprintf("Autoplay speed: %v per step.", speeds[a.speed])
		case k.Code == KeyDown || k.Is('-', '_'):
			a.speed = max(a.speed-1, 0)
			msg = fmt.Sprintf("Autoplay speed: %v per step.", speeds[a.speed])
		case k.Is('t', 'T'):
			a.showTable = !a.showTable
		case k.Is('h', 'H', '?'):
			a.help()
		case k.Is('i', 'I'):
			return actNewInput
		case k.Code == KeyEsc || k.Is('m', 'M'):
			return actMenu
		default:
			msg = "Unknown key. Press h for the list of controls."
		}
	}
}

func (a *App) renderSession(s *Sim, playing bool, msg string) {
	a.clear()
	m, c := s.M, s.Cfg

	status := s.Status.String()
	switch {
	case playing:
		status = green(fmt.Sprintf("▶ PLAYING (%v/step)", speeds[a.speed]))
	case s.Status == Accepted:
		status = green(status)
	case s.Status == Rejected:
		status = red(status)
	case s.Status != Running:
		status = yellow(status)
	default:
		status = cyan("❚❚ " + status)
	}

	fmt.Printf("%s  %s\n", bold(m.Name), dim("regex: "+m.Regex))
	fmt.Printf("Input %s    Step %s    State %s    %s\n",
		bold(quoteInput(s.Input)),
		bold(fmt.Sprintf("%d/%d", c.Step, MaxSteps)),
		bold(cyan(c.State)),
		status)
	fmt.Println()
	printTape(c)
	fmt.Println()

	last := dim("— (initial configuration, no rule applied yet)")
	if c.Last != nil {
		last = yellow(c.Last.String())
	}
	fmt.Printf("  Last rule  %s\n", last)
	var nextPtr *Transition
	if n, ok := s.Next(); ok {
		nextPtr = &n
		fmt.Printf("  Next rule  %s\n", cyan(n.String()))
	} else {
		fmt.Printf("  Next rule  %s\n", dim("— (halted)"))
	}

	if a.showTable {
		fmt.Println()
		printTable(m, c.Last, nextPtr)
	}
	if s.Halted() {
		fmt.Println()
		fmt.Println("  " + resultLine(s))
	}
	if msg != "" {
		fmt.Println()
		fmt.Println("  " + yellow(msg))
	}
	fmt.Println()
	a.legend()
}

func (a *App) legend() {
	if a.t.Raw {
		fmt.Println(dim("  →/n/Enter step   ←/b back   Space play/pause   ↑/↓ speed   r run to end   0 reset"))
		fmt.Println(dim("  t table   i new input   m/Esc machines   h help   q quit"))
	} else {
		fmt.Println(dim("  Type a command, then Enter:  Enter/n step   b back   p play (Enter pauses)   r run to end"))
		fmt.Println(dim("  0 reset   + / - speed   t table   i new input   m machines   h help   q quit"))
	}
}

func (a *App) help() {
	a.clear()
	fmt.Println(bold("Keyboard controls"))
	if a.t.Raw {
		fmt.Println(dim("Keys act immediately; no need to press Enter."))
	} else {
		fmt.Println(dim("Line mode: type the key's letter and press Enter. Arrow keys and Space need key mode (macOS/Linux terminal)."))
	}
	fmt.Println()
	rows := [][2]string{
		{"→  n  Enter", "step forward one clock cycle"},
		{"←  b", "step back one clock cycle (undo)"},
		{"Space  p", "play / pause automatic stepping (any key pauses)"},
		{"↑  +", "faster autoplay"},
		{"↓  -", "slower autoplay"},
		{"r", "run to completion (accept, reject, or a limit)"},
		{"0", "reset to the initial configuration"},
		{"t", "show / hide the transition table"},
		{"i", "enter a new input string for this machine"},
		{"m  Esc", "back to the machine list"},
		{"h  ?", "this help"},
		{"q  Ctrl+C", "quit"},
	}
	for _, r := range rows {
		fmt.Printf("  %-14s %s\n", cyan(r[0]), r[1])
	}
	fmt.Println()
	fmt.Println(bold("Reading the display"))
	fmt.Println("  Tape       the cells around the head; the highlighted [x] cell is under the head")
	fmt.Printf("  %c          the blank symbol; the tape is blank to the right of the input\n", Blank)
	fmt.Println("  Last rule  the transition δ(state, read) = (new state, write, move) that produced this configuration")
	fmt.Println("  Next rule  the transition that the next step will apply")
	fmt.Println()
	a.t.Drain()
	if a.t.Raw {
		a.t.Command(dim("Press any key to return…"))
	} else {
		a.t.Command(dim("Press Enter to return…"))
	}
}
