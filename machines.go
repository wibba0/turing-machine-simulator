package main

// r is shorthand for writing transition-table rows.
func r(from string, read rune, to string, write rune, mv Move) Transition {
	return Transition{From: from, Read: read, To: to, Write: write, Move: mv}
}

// Machines returns the built-in machines, each already compiled and validated.
// Every machine scans left to right, writes back the symbol it read, and decides
// when it reaches the first blank. That is the TM encoding of a DFA, which is
// exactly enough power for a regular language.
func Machines() []*Machine {
	ms := []*Machine{
		{
			ID:    "anbm",
			Name:  "a^n b^m (n ≥ 1, m ≥ 1)",
			Regex: "a+b+",
			Description: "Accepts one or more a's followed by one or more b's. " +
				"Rejects an empty string, a b before any a, an a after a b, or a string with no b.",
			States: []string{"q0", "q1", "q2", "q_accept", "q_reject"},
			Input:  []rune{'a', 'b'},
			Tape:   []rune{'a', 'b', Blank},
			Start:  "q0", Accept: "q_accept", Reject: "q_reject",
			Rules: []Transition{
				// q0: nothing read yet; an a is required
				r("q0", 'a', "q1", 'a', Right),
				r("q0", 'b', "q_reject", 'b', Right),
				r("q0", Blank, "q_reject", Blank, Right),
				// q1: in the block of a's
				r("q1", 'a', "q1", 'a', Right),
				r("q1", 'b', "q2", 'b', Right),
				r("q1", Blank, "q_reject", Blank, Right),
				// q2: in the block of b's
				r("q2", 'a', "q_reject", 'a', Right),
				r("q2", 'b', "q2", 'b', Right),
				r("q2", Blank, "q_accept", Blank, Right),
			},
		},
		{
			ID:    "parity",
			Name:  "Even parity (even number of 1s)",
			Regex: "(0*10*1)*0*",
			Description: "Accepts binary strings that contain an even number of 1s (including zero 1s). " +
				"The state records the parity of the 1s seen so far.",
			States: []string{"q_even", "q_odd", "q_accept", "q_reject"},
			Input:  []rune{'0', '1'},
			Tape:   []rune{'0', '1', Blank},
			Start:  "q_even", Accept: "q_accept", Reject: "q_reject",
			Rules: []Transition{
				r("q_even", '0', "q_even", '0', Right),
				r("q_even", '1', "q_odd", '1', Right),
				r("q_even", Blank, "q_accept", Blank, Right),
				r("q_odd", '0', "q_odd", '0', Right),
				r("q_odd", '1', "q_even", '1', Right),
				r("q_odd", Blank, "q_reject", Blank, Right),
			},
		},
		{
			ID:    "ends01",
			Name:  "Binary strings ending in 01",
			Regex: "(0|1)*01",
			Description: "Accepts binary strings whose last two symbols are 0 then 1. " +
				"The state records how much of the suffix 01 has just been read.",
			States: []string{"q0", "q1", "q2", "q_accept", "q_reject"},
			Input:  []rune{'0', '1'},
			Tape:   []rune{'0', '1', Blank},
			Start:  "q0", Accept: "q_accept", Reject: "q_reject",
			Rules: []Transition{
				// q0: no progress toward the suffix 01
				r("q0", '0', "q1", '0', Right),
				r("q0", '1', "q0", '1', Right),
				r("q0", Blank, "q_reject", Blank, Right),
				// q1: last symbol read was 0
				r("q1", '0', "q1", '0', Right),
				r("q1", '1', "q2", '1', Right),
				r("q1", Blank, "q_reject", Blank, Right),
				// q2: last two symbols read were 01
				r("q2", '0', "q1", '0', Right),
				r("q2", '1', "q0", '1', Right),
				r("q2", Blank, "q_accept", Blank, Right),
			},
		},
	}
	for _, m := range ms {
		if err := m.Compile(); err != nil {
			panic(err) // a built-in definition is broken: fail loudly at startup
		}
	}
	return ms
}

// FindMachine returns the machine with the given ID, or nil.
func FindMachine(ms []*Machine, id string) *Machine {
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	return nil
}
