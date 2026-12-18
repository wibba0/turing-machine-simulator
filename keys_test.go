package main

// Keyboard tests. They replay the exact bytes a terminal sends for each key
// (for example ESC [ C for the right arrow) through the same decoder and the
// same screens the program uses, in both key mode (raw) and line mode.

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	up    = "\x1b[A"
	down  = "\x1b[B"
	right = "\x1b[C"
	left  = "\x1b[D"
	esc   = "\x1b"
	ctrlC = "\x03"
	bksp  = "\x7f"
)

// captureStdout sends the program's screen output to a temp file and returns
// a function that reads it back.
func captureStdout(t *testing.T) func() string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = f
	t.Cleanup(func() { os.Stdout = old; f.Close() })
	return func() string {
		b, _ := os.ReadFile(f.Name())
		return string(b)
	}
}

const waitMark = "\x00wait:"

// sleepThen makes a chunk that waits d before sending keys.
func sleepThen(d time.Duration, keys string) string { return waitMark + d.String() + "\x00" + keys }

// typist feeds chunks of key bytes with a pause between them, like a person typing.
func typist(gap time.Duration, chunks ...string) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		for _, c := range chunks {
			time.Sleep(gap)
			if strings.HasPrefix(c, waitMark) {
				parts := strings.SplitN(c[len(waitMark):], "\x00", 2)
				d, _ := time.ParseDuration(parts[0])
				time.Sleep(d)
				c = parts[1]
			}
			pw.Write([]byte(c))
		}
		time.Sleep(gap)
		pw.Close()
	}()
	return pr
}

func newApp(raw bool, r io.Reader) *App {
	return &App{t: newScriptedTerminal(raw, r), ms: Machines(), speed: len(speeds) - 1, showTable: true}
}

// session runs one step-by-step session on machine/input with the scripted keys.
func session(t *testing.T, raw bool, machine, input string, gap time.Duration, chunks ...string) (*Sim, *App, action) {
	t.Helper()
	captureStdout(t)
	s, err := NewSim(FindMachine(Machines(), machine), input)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(raw, typist(gap, chunks...))
	done := make(chan action, 1)
	go func() { done <- a.session(s) }()
	select {
	case act := <-done:
		return s, a, act
	case <-time.After(10 * time.Second):
		t.Fatal("session did not finish: a key was not handled")
		return nil, nil, 0
	}
}

func each(chunks string) []string { // "abc" -> "a","b","c": one key press per chunk
	var out []string
	for _, r := range chunks {
		out = append(out, string(r))
	}
	return out
}

const gap = 15 * time.Millisecond

// ---------------------------------------------------------------------------

func TestDecodeKeyBytes(t *testing.T) {
	in := up + down + right + left + "\x1bOC" + " " + "\r\n" + "\n" + bksp + "\x08" + ctrlC + "\x04" + "aε" + "\x1bq"
	want := []Key{
		{Code: KeyUp}, {Code: KeyDown}, {Code: KeyRight}, {Code: KeyLeft}, {Code: KeyRight},
		{Code: KeyRune, Rune: ' '}, {Code: KeyEnter}, {Code: KeyEnter},
		{Code: KeyBackspace}, {Code: KeyBackspace}, {Code: KeyInterrupt}, {Code: KeyEOF},
		{Code: KeyRune, Rune: 'a'}, {Code: KeyRune, Rune: 'ε'},
		{Code: KeyEsc}, {Code: KeyRune, Rune: 'q'},
	}
	term := newScriptedTerminal(true, strings.NewReader(in))
	for i, w := range want {
		if got := term.Next(); got != w {
			t.Errorf("key %d: got %+v, want %+v", i, got, w)
		}
	}
	if got := term.Next(); got.Code != KeyEOF {
		t.Errorf("after the input ends: got %+v, want EOF", got)
	}
}

func TestKeysStepForwardAndBack(t *testing.T) {
	cases := []struct {
		name   string
		keys   []string
		step   int
		state  string
		status Status
	}{
		{"right arrow steps", []string{right, right, "q"}, 2, "q1", Running},
		{"n and s step", []string{"n", "s", "N", "q"}, 3, "q2", Running},
		{"Enter steps (\\n and \\r)", []string{"\n", "\r", "q"}, 2, "q1", Running},
		{"left arrow goes back", []string{right, right, right, left, "q"}, 2, "q1", Running},
		{"b goes back", []string{"n", "n", "b", "q"}, 1, "q1", Running},
		{"back at step 0 stays", []string{left, "b", "q"}, 0, "q0", Running},
		{"0 resets", []string{"n", "n", "n", "0", "q"}, 0, "q0", Running},
		{"r runs to accept", []string{"r", "q"}, 4, "q_accept", Accepted},
		{"step after halt is ignored", []string{"r", right, "n", "\n", "q"}, 4, "q_accept", Accepted},
		{"back after halt resumes", []string{"r", left, "q"}, 3, "q2", Running},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _, act := session(t, true, "anbm", "aab", gap, c.keys...)
			if act != actQuit {
				t.Errorf("q should quit, got action %v", act)
			}
			if s.Cfg.Step != c.step || s.Cfg.State != c.state || s.Status != c.status {
				t.Errorf("got step %d state %s %v; want step %d state %s %v",
					s.Cfg.Step, s.Cfg.State, s.Status, c.step, c.state, c.status)
			}
		})
	}
}

func TestKeysRunRejects(t *testing.T) {
	s, _, _ := session(t, true, "anbm", "ba", gap, "r", "q")
	if s.Status != Rejected || s.Cfg.Step != 1 {
		t.Fatalf("got %v after %d steps, want REJECT after 1", s.Status, s.Cfg.Step)
	}
}

func TestKeysLeaveSession(t *testing.T) {
	cases := map[string]struct {
		keys []string
		want action
	}{
		"i new input":  {[]string{"i"}, actNewInput},
		"m menu":       {[]string{"m"}, actMenu},
		"Esc menu":     {[]string{esc}, actMenu},
		"q quit":       {[]string{"q"}, actQuit},
		"Q quit":       {[]string{"Q"}, actQuit},
		"Ctrl+C quit":  {[]string{ctrlC}, actQuit},
		"end of input": {nil, actQuit},
		"unknown key":  {[]string{"x", "%", "q"}, actQuit},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, got := session(t, true, "parity", "11", gap, c.keys...); got != c.want {
				t.Errorf("got action %v, want %v", got, c.want)
			}
		})
	}
}

func TestKeysTableHelpAndSpeed(t *testing.T) {
	_, a, _ := session(t, true, "parity", "11", gap, "t", "q")
	if a.showTable {
		t.Error("t should hide the transition table")
	}
	_, a, _ = session(t, true, "parity", "11", gap, "t", "T", "q")
	if !a.showTable {
		t.Error("pressing t twice should show the table again")
	}

	// Speeds start at the fastest; ↓ and - slow down, ↑ and + speed up (clamped at both ends).
	top := len(speeds) - 1
	_, a, _ = session(t, true, "parity", "11", gap, up, "+", "q")
	if a.speed != top {
		t.Errorf("speed went past the fastest: %d", a.speed)
	}
	_, a, _ = session(t, true, "parity", "11", gap, down, "-", "q")
	if a.speed != top-2 {
		t.Errorf("speed = %d, want %d", a.speed, top-2)
	}
	_, a, _ = session(t, true, "parity", "11", gap, down, down, down, down, down, down, "+", "q")
	if a.speed != 1 {
		t.Errorf("speed = %d, want 1 (clamped at slowest, then +1)", a.speed)
	}

	// h opens help; any key returns to the session, which keeps its state.
	s, _, act := session(t, true, "parity", "11", 60*time.Millisecond, "n", "h", "x", "?", " ", "q")
	if act != actQuit || s.Cfg.Step != 1 {
		t.Errorf("after help: action %v, step %d; want quit at step 1", act, s.Cfg.Step)
	}
}

func TestSpaceAutoplaysToTheEnd(t *testing.T) {
	// fastest speed (80 ms/step); "aabb" needs 5 steps
	s, _, _ := session(t, true, "anbm", "aabb", 0, " ", sleepThen(900*time.Millisecond, "q"))
	if s.Status != Accepted || s.Cfg.Step != 5 {
		t.Fatalf("autoplay: got %v after %d steps, want ACCEPT after 5", s.Status, s.Cfg.Step)
	}
}

func TestAnyKeyPausesAutoplay(t *testing.T) {
	captureStdout(t)
	s, _ := NewSim(FindMachine(Machines(), "anbm"), "aabbbbbb")
	a := newApp(true, typist(300*time.Millisecond, " ", "x", "q"))
	a.speed = 0 // slowest: 1.2 s per step, so the pause lands before the first step
	act := a.session(s)
	if act != actQuit || s.Cfg.Step != 0 || s.Status != Running {
		t.Fatalf("got action %v, step %d, %v; want a pause at step 0 then quit", act, s.Cfg.Step, s.Status)
	}
}

func TestPWorksLikeSpace(t *testing.T) {
	s, _, _ := session(t, true, "parity", "0110", 0, "p", sleepThen(900*time.Millisecond, "q"))
	if s.Status != Accepted {
		t.Fatalf("p should autoplay to the end, got %v", s.Status)
	}
}

// ---------------------------------------------------------------------------
// Line mode (Windows, piped input, -linemode): command letters + Enter.

func TestLineModeCommands(t *testing.T) {
	s, _, act := session(t, false, "anbm", "aab", gap, "n\n", "next\n", "\n", "b\n", "q\n")
	if act != actQuit || s.Cfg.Step != 2 {
		t.Fatalf("line mode: action %v, step %d; want quit at step 2", act, s.Cfg.Step)
	}
	s, _, act = session(t, false, "anbm", "aab", gap, "r\n", "i\n")
	if act != actNewInput || s.Status != Accepted {
		t.Fatalf("line mode: action %v, %v; want new input after ACCEPT", act, s.Status)
	}
	s, _, _ = session(t, false, "anbm", "aab", gap, "  r  \n", "b\n", "0\n", "q\n")
	if s.Cfg.Step != 0 {
		t.Fatalf("line mode with spaces: step %d, want 0", s.Cfg.Step)
	}
}

func TestLineModePlayThenEnterPauses(t *testing.T) {
	captureStdout(t)
	s, _ := NewSim(FindMachine(Machines(), "anbm"), "aabbbbbb")
	a := newApp(false, typist(300*time.Millisecond, "p\n", "\n", "q\n"))
	a.speed = 0
	if act := a.session(s); act != actQuit || s.Cfg.Step != 0 {
		t.Fatalf("got action %v, step %d; want pause at step 0 then quit", act, s.Cfg.Step)
	}
}

// ---------------------------------------------------------------------------
// Whole program flows: menu → input prompt → session → back out.

func runApp(t *testing.T, raw bool, gap time.Duration, chunks ...string) string {
	t.Helper()
	out := captureStdout(t)
	a := newApp(raw, typist(gap, chunks...))
	done := make(chan struct{})
	go func() { a.Run(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("program did not exit")
	}
	return out()
}

func TestKeyModeFullFlow(t *testing.T) {
	out := runApp(t, true, 40*time.Millisecond,
		"x",               // invalid menu key
		"2",               // parity machine, no Enter needed
		"1", "0", "1", "1", "\r", // type the input; Enter confirms
		right, right, "r", // step twice, then run to the end
		"i",               // new input, same machine
		"1", "1", "x", bksp, "\r", // Backspace removes the typo
		"r", "m",          // run, back to the menu
		"3", "\r",         // ends01, empty line goes back to the menu
		"q")
	for _, want := range []string{
		"Press 1-3 to pick a machine",
		"Pick a number from 1 to 3",
		`✘ REJECT after 5 steps — "1011" is not in L((0*10*1)*0*)`,
		`✔ ACCEPT after 3 steps — "11" is in L((0*10*1)*0*)`,
		"Binary strings ending in 01",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q", want)
		}
	}
}

func TestLineModeFullFlow(t *testing.T) {
	out := runApp(t, false, 0, strings.Join([]string{
		"1",     // a^n b^m
		"abc",   // invalid symbol
		"aab",   // valid
		"", "r", // Enter steps, r runs
		"i", `""`, "r", // the empty string
		"i", "ε", "r",
		"m", "q",
	}, "\n")+"\n")
	for _, want := range []string{
		"Type 1-3 then Enter",
		"symbol 'c' at position 3 is not in Σ = {a, b}",
		`✔ ACCEPT after 4 steps — "aab" is in L(a+b+)`,
		"✘ REJECT after 1 steps — ε (empty string) is not in L(a+b+)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q", want)
		}
	}
	if strings.Count(out, "ε (empty string) is not in") != 2 {
		t.Error(`both "" and ε should enter the empty string`)
	}
}

func TestInputPromptCtrlCQuits(t *testing.T) {
	runApp(t, true, gap, "1", "a", ctrlC) // must return instead of hanging
}
