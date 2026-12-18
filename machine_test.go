package main

import (
	"regexp"
	"strings"
	"testing"
)

// allStrings returns every string over alphabet of length 0..maxLen.
func allStrings(alphabet []rune, maxLen int) []string {
	out := []string{""}
	layer := []string{""}
	for n := 1; n <= maxLen; n++ {
		var next []string
		for _, w := range layer {
			for _, a := range alphabet {
				next = append(next, w+string(a))
			}
		}
		out = append(out, next...)
		layer = next
	}
	return out
}

// Each machine must agree with its own regular expression on every string up
// to length 12 (8191 strings per binary machine).
func TestMachinesMatchTheirRegex(t *testing.T) {
	for _, m := range Machines() {
		re := regexp.MustCompile("^(?:" + m.Regex + ")$")
		for _, w := range allStrings(m.Input, 12) {
			s, err := NewSim(m, w)
			if err != nil {
				t.Fatalf("%s: NewSim(%q): %v", m.ID, w, err)
			}
			got := s.Run()
			want := Rejected
			if re.MatchString(w) {
				want = Accepted
			}
			if got != want {
				t.Errorf("%s on %q: got %v, want %v", m.ID, w, got, want)
			}
			// A right-moving machine reads each cell once, so it halts within |w|+1
			// steps, and it can only accept on the blank after the input: exactly |w|+1.
			if s.Cfg.Step > len(w)+1 || (got == Accepted && s.Cfg.Step != len(w)+1) {
				t.Errorf("%s on %q: %v after %d steps (|w|+1 = %d)", m.ID, w, got, s.Cfg.Step, len(w)+1)
			}
		}
	}
}

func TestStepByStepAndBack(t *testing.T) {
	m := FindMachine(Machines(), "anbm")
	s, _ := NewSim(m, "ab")
	wantStates := []string{"q0", "q1", "q2", "q_accept"}
	for i, q := range wantStates {
		if s.Cfg.State != q || s.Cfg.Step != i || s.Cfg.Head != i {
			t.Fatalf("step %d: state=%s step=%d head=%d, want %s %d %d", i, s.Cfg.State, s.Cfg.Step, s.Cfg.Head, q, i, i)
		}
		s.Step()
	}
	if s.Status != Accepted || s.Step() {
		t.Fatalf("expected a halted ACCEPT, got %v", s.Status)
	}
	if !s.Back() || s.Status != Running || s.Cfg.State != "q2" {
		t.Fatalf("Back did not restore q2: %v %s", s.Status, s.Cfg.State)
	}
	for s.Back() {
	}
	if s.Cfg.Step != 0 || s.Cfg.State != "q0" || string(s.Cfg.Tape) != "ab_" {
		t.Fatalf("reset failed: %+v", s.Cfg)
	}
}

func TestInputValidation(t *testing.T) {
	m := FindMachine(Machines(), "parity")
	for _, bad := range []string{"012", "a", "1_0", strings.Repeat("1", MaxInputLen+1)} {
		if _, err := NewSim(m, bad); err == nil {
			t.Errorf("input %q should be rejected", bad)
		}
	}
	for _, ok := range []string{"", "0", strings.Repeat("10", MaxInputLen/2)} {
		if _, err := NewSim(m, ok); err != nil {
			t.Errorf("input %q should be accepted: %v", ok, err)
		}
	}
}

func base() *Machine {
	return &Machine{
		ID: "test", States: []string{"q0", "acc", "rej"},
		Input: []rune{'a'}, Tape: []rune{'a', Blank},
		Start: "q0", Accept: "acc", Reject: "rej",
	}
}

func TestCompileRejectsNonDeterminism(t *testing.T) {
	m := base()
	m.Rules = []Transition{
		r("q0", 'a', "acc", 'a', Right),
		r("q0", 'a', "rej", 'a', Right),
		r("q0", Blank, "rej", Blank, Right),
	}
	if err := m.Compile(); err == nil || !strings.Contains(err.Error(), "non-deterministic") {
		t.Fatalf("want non-determinism error, got %v", err)
	}
}

func TestCompileRejectsPartialDelta(t *testing.T) {
	m := base()
	m.Rules = []Transition{r("q0", 'a', "acc", 'a', Right)}
	if err := m.Compile(); err == nil || !strings.Contains(err.Error(), "not total") {
		t.Fatalf("want totality error, got %v", err)
	}
}

func TestStepLimit(t *testing.T) {
	m := base()
	m.Rules = []Transition{ // loops forever without moving
		r("q0", 'a', "q0", 'a', Stay),
		r("q0", Blank, "q0", Blank, Stay),
	}
	if err := m.Compile(); err != nil {
		t.Fatal(err)
	}
	s, _ := NewSim(m, "a")
	if got := s.Run(); got != StepLimit || s.Cfg.Step != MaxSteps {
		t.Fatalf("got %v after %d steps, want step limit after %d", got, s.Cfg.Step, MaxSteps)
	}
}

func TestTapeLimit(t *testing.T) {
	m := base()
	m.Rules = []Transition{ // runs right forever
		r("q0", 'a', "q0", 'a', Right),
		r("q0", Blank, "q0", Blank, Right),
	}
	if err := m.Compile(); err != nil {
		t.Fatal(err)
	}
	s, _ := NewSim(m, "a")
	if got := s.Run(); got != TapeLimit || len(s.Cfg.Tape) != MaxTapeLen {
		t.Fatalf("got %v with tape length %d, want tape limit at %d", got, len(s.Cfg.Tape), MaxTapeLen)
	}
}

func TestLeftEdgeStaysPut(t *testing.T) {
	m := base()
	m.Rules = []Transition{
		r("q0", 'a', "q0", Blank, Left), // erase and try to move off the left edge
		r("q0", Blank, "acc", Blank, Right),
	}
	if err := m.Compile(); err != nil {
		t.Fatal(err)
	}
	s, _ := NewSim(m, "a")
	s.Step()
	if s.Cfg.Head != 0 {
		t.Fatalf("head moved off the left edge: %d", s.Cfg.Head)
	}
	if s.Run() != Accepted {
		t.Fatalf("want accept, got %v", s.Status)
	}
}
