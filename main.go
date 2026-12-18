// Command tmsim is an interactive Turing Machine simulator for regular languages.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
)

// Exit codes for batch mode.
const (
	exitAccept = 0
	exitReject = 1
	exitError  = 2
	exitLimit  = 3
)

func main() {
	list := flag.Bool("list", false, "list the built-in machines and exit")
	machineID := flag.String("machine", "", "machine ID to use in batch mode (see -list)")
	input := flag.String("input", "", "input string; with -machine, run it non-interactively and print the trace")
	quiet := flag.Bool("quiet", false, "batch mode: print only the result line")
	plain := flag.Bool("plain", runtime.GOOS == "windows", "no colours and no screen clearing")
	lineMode := flag.Bool("linemode", false, "type commands and press Enter instead of single-key controls")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  tmsim                                 interactive simulator")
		fmt.Fprintln(os.Stderr, "  tmsim -list                           list machines")
		fmt.Fprintln(os.Stderr, "  tmsim -machine anbm                   print a machine's formal definition")
		fmt.Fprintln(os.Stderr, "  tmsim -machine anbm -input aabbb      run one input and print the trace")
		fmt.Fprintln(os.Stderr, "\nFlags:")
		flag.PrintDefaults()
	}
	flag.Parse()

	st.on = !*plain && isTerminal(os.Stdout) && os.Getenv("NO_COLOR") == ""
	ms := Machines()

	if *list {
		for _, m := range ms {
			fmt.Printf("%-8s %-34s regex: %s\n", m.ID, m.Name, m.Regex)
		}
		return
	}

	inputSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "input" {
			inputSet = true
		}
	})
	if *machineID != "" || inputSet {
		os.Exit(batch(ms, *machineID, *input, inputSet, *quiet))
	}

	t := NewTerminal(!*lineMode)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		t.Close()
		fmt.Println()
		os.Exit(130)
	}()
	defer t.Close()

	app := &App{t: t, ms: ms, fancy: st.on, speed: 2, showTable: true}
	app.Run()
	fmt.Println("Goodbye.")
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// batch runs one input without interaction and prints every configuration.
func batch(ms []*Machine, id, input string, inputSet, quiet bool) int {
	ids := make([]string, len(ms))
	for i, m := range ms {
		ids[i] = m.ID
	}
	if id == "" {
		fmt.Fprintf(os.Stderr, "-input needs -machine (one of: %s)\n", strings.Join(ids, ", "))
		return exitError
	}
	m := FindMachine(ms, id)
	if m == nil {
		fmt.Fprintf(os.Stderr, "unknown machine %q (one of: %s)\n", id, strings.Join(ids, ", "))
		return exitError
	}
	if !inputSet {
		fmt.Printf("%s  (id: %s)\n%s\n\n", bold(m.Name), m.ID, m.Description)
		printDefinition(m)
		fmt.Println()
		printTable(m, nil, nil)
		return exitAccept
	}

	s, err := NewSim(m, input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid input:", err)
		return exitError
	}
	if !quiet {
		fmt.Printf("%s on input %s\n\n", bold(m.Name), quoteInput(input))
		fmt.Printf("%5s  %-10s  %-30s  %s\n", "step", "state", "tape  ([x] = head)", "rule applied")
		printTraceLine(s.Cfg)
		for s.Step() {
			printTraceLine(s.Cfg)
		}
		fmt.Println()
	} else {
		s.Run()
	}
	if s.Status == Running {
		s.Status = StepLimit
	}
	fmt.Println(resultLine(s))
	switch s.Status {
	case Accepted:
		return exitAccept
	case Rejected:
		return exitReject
	default:
		return exitLimit
	}
}

func printTraceLine(c Config) {
	var b strings.Builder
	for i, sym := range c.Tape {
		if i > 0 {
			b.WriteByte(' ')
		}
		if i == c.Head {
			b.WriteString("[" + string(sym) + "]")
		} else {
			b.WriteRune(sym)
		}
	}
	rule := ""
	if c.Last != nil {
		rule = c.Last.String()
	}
	fmt.Printf("%5d  %-10s  %-30s  %s\n", c.Step, c.State, b.String(), rule)
}
