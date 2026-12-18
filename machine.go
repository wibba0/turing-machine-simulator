package main

import (
	"fmt"
	"sort"
	"strings"
)

// Blank is the tape's blank symbol (written ⊔ in most textbooks).
const Blank = '_'

// Operational limits. These are documented in README.md under "Limitations".
const (
	MaxInputLen = 64   // longest input string accepted at the prompt
	MaxTapeLen  = 256  // tape cells the simulator will ever allocate
	MaxSteps    = 1000 // clock cycles before the run is halted as a suspected infinite loop
)

// Move is a tape-head direction.
type Move int

const (
	Left  Move = -1
	Stay  Move = 0
	Right Move = 1
)

func (m Move) String() string {
	switch m {
	case Left:
		return "L"
	case Right:
		return "R"
	default:
		return "S"
	}
}

// Transition is one entry of the transition function:
// δ(From, Read) = (To, Write, Move).
type Transition struct {
	From  string
	Read  rune
	To    string
	Write rune
	Move  Move
}

func (t Transition) String() string {
	return fmt.Sprintf("δ(%s, %c) = (%s, %c, %s)", t.From, t.Read, t.To, t.Write, t.Move)
}

type key struct {
	state string
	sym   rune
}

// Machine is a deterministic single-tape Turing Machine
// M = (Q, Σ, Γ, δ, q0, q_accept, q_reject).
type Machine struct {
	ID          string // short name used on the command line
	Name        string
	Regex       string // the regular pattern the machine decides
	Description string
	States      []string // Q
	Input       []rune   // Σ
	Tape        []rune   // Γ  (Σ ∪ {Blank} ∪ any extra work symbols)
	Start       string   // q0
	Accept      string   // q_accept
	Reject      string   // q_reject
	Rules       []Transition

	delta map[key]Transition
}

// Compile validates the definition and builds the lookup table. It enforces:
//   - determinism: at most one rule per (state, symbol)
//   - totality:    exactly one rule for every non-halting state and every tape symbol
//   - well-formedness: every state and symbol used is declared, Σ ⊂ Γ, Blank ∈ Γ \ Σ
func (m *Machine) Compile() error {
	states := map[string]bool{}
	for _, q := range m.States {
		states[q] = true
	}
	tape := map[rune]bool{}
	for _, g := range m.Tape {
		tape[g] = true
	}
	for _, s := range []string{m.Start, m.Accept, m.Reject} {
		if !states[s] {
			return fmt.Errorf("%s: state %q not in Q", m.ID, s)
		}
	}
	if m.Accept == m.Reject {
		return fmt.Errorf("%s: q_accept must differ from q_reject", m.ID)
	}
	if !tape[Blank] {
		return fmt.Errorf("%s: blank symbol must be in Γ", m.ID)
	}
	for _, a := range m.Input {
		if a == Blank {
			return fmt.Errorf("%s: blank symbol must not be in Σ", m.ID)
		}
		if !tape[a] {
			return fmt.Errorf("%s: Σ must be a subset of Γ (missing %c)", m.ID, a)
		}
	}

	m.delta = map[key]Transition{}
	for _, r := range m.Rules {
		if !states[r.From] || !states[r.To] {
			return fmt.Errorf("%s: rule %v uses an undeclared state", m.ID, r)
		}
		if r.From == m.Accept || r.From == m.Reject {
			return fmt.Errorf("%s: rule %v leaves a halting state", m.ID, r)
		}
		if !tape[r.Read] || !tape[r.Write] {
			return fmt.Errorf("%s: rule %v uses a symbol outside Γ", m.ID, r)
		}
		k := key{r.From, r.Read}
		if _, dup := m.delta[k]; dup {
			return fmt.Errorf("%s: non-deterministic: two rules for δ(%s, %c)", m.ID, r.From, r.Read)
		}
		m.delta[k] = r
	}
	for _, q := range m.States {
		if q == m.Accept || q == m.Reject {
			continue
		}
		for _, g := range m.Tape {
			if _, ok := m.delta[key{q, g}]; !ok {
				return fmt.Errorf("%s: δ is not total: no rule for (%s, %c)", m.ID, q, g)
			}
		}
	}
	return nil
}

// Lookup returns δ(state, sym).
func (m *Machine) Lookup(state string, sym rune) (Transition, bool) {
	t, ok := m.delta[key{state, sym}]
	return t, ok
}

// ValidateInput checks an input string against Σ and the length bound.
func (m *Machine) ValidateInput(w string) error {
	runes := []rune(w)
	if len(runes) > MaxInputLen {
		return fmt.Errorf("input is %d symbols long; the maximum is %d", len(runes), MaxInputLen)
	}
	allowed := map[rune]bool{}
	for _, a := range m.Input {
		allowed[a] = true
	}
	for i, c := range runes {
		if !allowed[c] {
			return fmt.Errorf("symbol %q at position %d is not in Σ = %s", c, i+1, SetString(m.Input))
		}
	}
	return nil
}

// SetString renders a symbol set like {a, b}.
func SetString(syms []rune) string {
	parts := make([]string, len(syms))
	for i, s := range syms {
		parts[i] = string(s)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// StateSet renders Q like {q0, q1, ...}.
func StateSet(qs []string) string {
	return "{" + strings.Join(qs, ", ") + "}"
}

// SortedRules returns the rules ordered by state (declaration order) then tape symbol (Γ order).
func (m *Machine) SortedRules() []Transition {
	qi := map[string]int{}
	for i, q := range m.States {
		qi[q] = i
	}
	gi := map[rune]int{}
	for i, g := range m.Tape {
		gi[g] = i
	}
	out := append([]Transition(nil), m.Rules...)
	sort.SliceStable(out, func(i, j int) bool {
		if qi[out[i].From] != qi[out[j].From] {
			return qi[out[i].From] < qi[out[j].From]
		}
		return gi[out[i].Read] < gi[out[j].Read]
	})
	return out
}

// ---------------------------------------------------------------------------
// Simulation

// Status of a run.
type Status int

const (
	Running Status = iota
	Accepted
	Rejected
	StepLimit
	TapeLimit
)

func (s Status) String() string {
	switch s {
	case Accepted:
		return "ACCEPT"
	case Rejected:
		return "REJECT"
	case StepLimit:
		return "HALTED: step limit reached"
	case TapeLimit:
		return "HALTED: tape limit reached"
	default:
		return "RUNNING"
	}
}

// Config is one instantaneous description of the machine.
type Config struct {
	Tape  []rune
	Head  int
	State string
	Step  int
	Last  *Transition // the rule that produced this configuration (nil at step 0)
}

func (c Config) clone() Config {
	c.Tape = append([]rune(nil), c.Tape...)
	return c
}

// Sim runs a Machine on one input, keeping a history so the user can step back.
type Sim struct {
	M       *Machine
	Input   string
	Cfg     Config
	Status  Status
	history []Config
}

// NewSim places the input on the tape (followed by one blank), the head on the
// leftmost cell, and the machine in q0.
func NewSim(m *Machine, input string) (*Sim, error) {
	if err := m.ValidateInput(input); err != nil {
		return nil, err
	}
	tape := append([]rune(input), Blank)
	return &Sim{
		M:      m,
		Input:  input,
		Cfg:    Config{Tape: tape, Head: 0, State: m.Start},
		Status: Running,
	}, nil
}

// Halted reports whether the run is over.
func (s *Sim) Halted() bool { return s.Status != Running }

// Next returns the rule that the next Step would apply.
func (s *Sim) Next() (Transition, bool) {
	if s.Halted() {
		return Transition{}, false
	}
	return s.M.Lookup(s.Cfg.State, s.Cfg.Tape[s.Cfg.Head])
}

// Step performs one clock cycle. It returns false if the machine had already halted.
func (s *Sim) Step() bool {
	if s.Halted() {
		return false
	}
	if s.Cfg.Step >= MaxSteps {
		s.Status = StepLimit
		return false
	}
	t, ok := s.Next()
	if !ok {
		// Unreachable for a compiled (total) machine; treated as an implicit reject.
		s.Status = Rejected
		return false
	}
	s.history = append(s.history, s.Cfg.clone())

	c := s.Cfg.clone()
	c.Tape[c.Head] = t.Write
	c.State = t.To
	c.Step++
	c.Last = &t
	c.Head += int(t.Move)
	if c.Head < 0 {
		c.Head = 0 // standard convention: moving left off the left end leaves the head in place
	}
	if c.Head >= len(c.Tape) {
		if len(c.Tape) >= MaxTapeLen {
			c.Head = len(c.Tape) - 1
			s.Cfg = c
			s.Status = TapeLimit
			return true
		}
		c.Tape = append(c.Tape, Blank) // the tape is unbounded to the right: grow it on demand
	}
	s.Cfg = c

	switch c.State {
	case s.M.Accept:
		s.Status = Accepted
	case s.M.Reject:
		s.Status = Rejected
	}
	return true
}

// Back undoes the last step. It returns false at step 0.
func (s *Sim) Back() bool {
	if len(s.history) == 0 {
		return false
	}
	s.Cfg = s.history[len(s.history)-1]
	s.history = s.history[:len(s.history)-1]
	s.Status = Running
	return true
}

// Run steps until the machine halts.
func (s *Sim) Run() Status {
	for s.Step() {
	}
	if s.Status == Running { // Step returned false only because of the step limit
		s.Status = StepLimit
	}
	return s.Status
}
