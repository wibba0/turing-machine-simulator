# Interactive Turing Machine Simulator

A command-line teaching tool, written in **Go** (standard library only), that simulates deterministic single-tape Turing Machines (TMs) which decide regular languages. You choose a machine, type an input string, and then watch the machine run one clock cycle at a time. At each step the display shows the tape, the head position, the current state, the rule just applied and the rule about to fire. You can step forward, step back, play the run as an animation, or jump straight to the Accept/Reject result.

```
a^n b^m (n ≥ 1, m ≥ 1)  regex: a+b+
Input "aabb"    Step 2/1000    State q1    ❚❚ RUNNING

  Tape    a   a  [b]  b   _
  Head            ▲
  Cell    0   1   2   3   4
  head position = 2   tape length = 5 (max 256)

  Last rule  δ(q1, a) = (q1, a, R)
  Next rule  δ(q1, b) = (q2, b, R)
```

---

## 1. Building and running on macOS

### Requirements
* macOS 11 or later (Intel or Apple Silicon)
* Go 1.21 or newer. Install it with Homebrew (`brew install go`) or download the installer from <https://go.dev/dl/>. Check it with `go version`.

There are no third-party dependencies, so no network access is needed after Go is installed.

### Build and run
```bash
cd tmsim
go build -o tmsim .     # or: make build
./tmsim                 # starts the interactive simulator
```

The included script does both steps:
```bash
chmod +x run.sh
./run.sh
```

### Other ways to run it
| Command | What it does |
|---|---|
| `./tmsim` | Interactive simulator |
| `./tmsim -list` | List the built-in machines and their IDs |
| `./tmsim -machine anbm` | Print a machine's formal definition and transition table |
| `./tmsim -machine anbm -input aabbb` | Run one input without interaction and print the full trace |
| `./tmsim -machine parity -input 1011 -quiet` | Print only the result line |
| `./tmsim -plain` | No colours or screen clearing (also respects the `NO_COLOR` variable) |
| `./tmsim -linemode` | Type commands and press Enter instead of single-key controls |
| `make test` / `go test ./...` | Run the test suite |
| `make demo` | Build and run three example traces |

In batch mode the exit code is the verdict: `0` accept, `1` reject, `2` invalid input or usage, `3` a step or tape limit was reached.

---

## 2. Using the simulator

1. **Pick a machine** by pressing `1`, `2` or `3`.
2. **Read the machine screen.** It shows the formal definition, the transition table and the input rules: the allowed alphabet Σ, the length bounds (0–64), the start state, and that the head starts on cell 0.
3. **Type an input string** and press Enter. Type `""` or `ε` for the empty string, or press Enter on an empty line to go back. An invalid string (for example a symbol outside Σ, or more than 64 symbols) is rejected with a message saying exactly what is wrong, and you are asked again.
4. **Step through the run** with the keyboard controls below.

### Keyboard controls

In a macOS (or Linux) terminal each key acts **immediately**, with no Enter needed:

| Key | Action |
|---|---|
| `→` `n` `Enter` | Step forward one clock cycle |
| `←` `b` | Step back one clock cycle (undo) |
| `Space` `p` | Play / pause automatic stepping (any key pauses) |
| `↑` `+` | Faster autoplay (5 speeds, 1.2 s down to 80 ms per step) |
| `↓` `-` | Slower autoplay |
| `r` | Run to completion (Accept, Reject or a limit) |
| `0` | Reset to the initial configuration |
| `t` | Show / hide the transition table |
| `i` | Enter a new input string for the same machine |
| `m` `Esc` | Back to the machine list |
| `h` `?` | Help screen |
| `q` `Ctrl+C` | Quit |

The transition table marks the rule that was just applied (`◀ last applied`) and the rule that will fire next (`▶ next`).

Single-key input works by putting the terminal in non-canonical mode with the system `stty` tool, and the original terminal settings are restored on exit, including after Ctrl+C. If stdin is not a terminal (for example when input is piped from a file), or you pass `-linemode`, or you run on Windows, the program uses **line mode** instead: type the command letter and press Enter (an empty line steps forward). Arrow keys and Space are not available in line mode.

---

## 3. The machines: formal definitions

All three machines use these conventions (Sipser):

* M = (Q, Σ, Γ, δ, q₀, q_accept, q_reject), with δ : (Q \ {q_accept, q_reject}) × Γ → Q × Γ × {L, R}.
* `_` is the blank symbol ⊔. It is in Γ but never in Σ.
* At the start the tape holds the input from cell 0 onward, every other cell is blank, the head is on cell 0, and the state is q₀.
* The machine halts as soon as it enters q_accept or q_reject.
* δ is **total**: every non-halting state has exactly one rule for every symbol in Γ. Missing cases are never implicitly rejected; every reject is an explicit rule. The program checks this, along with determinism, when it starts.

Each machine works like a DFA. It moves right one cell per step, writes back the symbol it read, and decides when it reaches the first blank. So on an input of length n it halts within n + 1 steps. Machine 1 may reject earlier, as soon as it sees a symbol out of order, and every accept happens on exactly step n + 1. This is all the power a regular language needs. A TM that only moves right and never changes the tape recognises exactly the regular languages.

### Machine 1: `anbm` — L₁ = { aⁿbᵐ | n ≥ 1, m ≥ 1 } = L(`a+b+`)

* Q = {q0, q1, q2, q_accept, q_reject}
* Σ = {a, b}
* Γ = {a, b, _}
* q₀ = q0, q_accept = q_accept, q_reject = q_reject
* Meaning of states: q0 = nothing read yet; q1 = inside the block of a's; q2 = inside the block of b's.

| δ | a | b | _ |
|---|---|---|---|
| **q0** | (q1, a, R) | (q_reject, b, R) | (q_reject, _, R) |
| **q1** | (q1, a, R) | (q2, b, R) | (q_reject, _, R) |
| **q2** | (q_reject, a, R) | (q2, b, R) | (q_accept, _, R) |

Accepts: `ab`, `aabbb`. Rejects: ε, `a`, `b`, `ba`, `aba`.

### Machine 2: `parity` — L₂ = { w ∈ {0,1}* | w has an even number of 1s } = L(`(0*10*1)*0*`)

* Q = {q_even, q_odd, q_accept, q_reject}
* Σ = {0, 1}
* Γ = {0, 1, _}
* q₀ = q_even, q_accept = q_accept, q_reject = q_reject
* Meaning of states: q_even / q_odd = the number of 1s read so far is even / odd.

| δ | 0 | 1 | _ |
|---|---|---|---|
| **q_even** | (q_even, 0, R) | (q_odd, 1, R) | (q_accept, _, R) |
| **q_odd** | (q_odd, 0, R) | (q_even, 1, R) | (q_reject, _, R) |

Accepts: ε, `0`, `11`, `1001`. Rejects: `1`, `10110`.

### Machine 3: `ends01` — L₃ = { w ∈ {0,1}* | w ends in 01 } = L(`(0|1)*01`)

* Q = {q0, q1, q2, q_accept, q_reject}
* Σ = {0, 1}
* Γ = {0, 1, _}
* q₀ = q0, q_accept = q_accept, q_reject = q_reject
* Meaning of states: q0 = no progress toward the suffix 01; q1 = the last symbol was 0; q2 = the last two symbols were 01.

| δ | 0 | 1 | _ |
|---|---|---|---|
| **q0** | (q1, 0, R) | (q0, 1, R) | (q_reject, _, R) |
| **q1** | (q1, 0, R) | (q2, 1, R) | (q_reject, _, R) |
| **q2** | (q1, 0, R) | (q0, 1, R) | (q_accept, _, R) |

Accepts: `01`, `1101`, `0001`. Rejects: ε, `0`, `10`, `011`.

---

## 4. Input constraints

| Constraint | Value |
|---|---|
| Input alphabet | Machine 1: `a`, `b`. Machines 2 and 3: `0`, `1`. Any other character, including the blank `_`, spaces and upper-case letters, is refused before execution. |
| Input length | 0 to 64 symbols. The empty string is entered as `""` or `ε`. |
| Initial state | q₀ of the chosen machine, with the head on cell 0 |
| Initial tape | The input in cells 0…n−1, followed by blanks |

All of these are shown on screen before you type an input.

---

## 5. Limitations

* **Maximum input length: 64 symbols** (`MaxInputLen`). Longer input is refused.
* **Maximum tape size: 256 cells** (`MaxTapeLen`). The tape is one-way infinite to the right, and cells are allocated as the head reaches them. If a machine tries to go past cell 255, the run halts with *HALTED: tape limit reached*. This is neither Accept nor Reject. The built-in machines never use more than 66 cells.
* **Maximum step count: 1000 clock cycles** (`MaxSteps`). A run that has not halted by then is stopped with *HALTED: step limit reached (possible infinite loop)*. A real TM can loop forever, and this limit is how the simulator handles that; a stopped run says nothing about membership. The built-in machines need at most 65 steps.
* **Determinism only. Non-deterministic transitions are not supported.** Each (state, symbol) pair may have **at most one** rule. A definition with two rules for the same pair, an undeclared state or symbol, or a missing rule is refused when the program starts. NTMs and ε-transitions are not modelled.
* **Single tape, single head.** Multi-tape and two-way-infinite tapes are not modelled. Moving left from cell 0 leaves the head on cell 0 (the standard convention).
* **Supported symbols.** Tape symbols are single Unicode characters. The built-in alphabets are {a, b} and {0, 1}, and `_` is reserved for the blank.
* **Fixed machine set.** The three machines are defined in `machines.go`. New ones can be added there (the program checks them at startup), but they cannot be loaded from a file at run time.
* **Regular languages only.** The machines decide regular languages, as the assignment requires. The engine itself supports L/R/Stay moves and rewriting the tape, so it could run non-regular deciders, but none is included.
* **Step-back history** holds a copy of the tape per step, so it is limited by `MaxSteps` × `MaxTapeLen` (at most ~1 MB).
* **Terminal requirements.** Colours and screen redraws need an ANSI terminal (macOS Terminal, iTerm2). Single-key controls need a Unix terminal with `stty`. Otherwise the program falls back to line mode and `-plain` output. Very narrow windows (under ~100 columns) may wrap lines; the tape view shows a 21-cell window that follows the head, with `…` marking hidden cells.

---

## 6. Project layout and testing

| File | Purpose |
|---|---|
| `machine.go` | TM model: validation (determinism and totality), configurations, Step / Back / Run, limits |
| `machines.go` | The three machine definitions (Q, Σ, Γ, δ, q₀, q_accept, q_reject) |
| `ui.go` | Interactive screens: machine menu, definition, input prompt, step view, help |
| `term.go`, `term_unix.go`, `term_other.go` | Keyboard input: raw single-key mode on macOS/Linux, line mode elsewhere |
| `main.go` | Command-line flags, batch/trace mode |
| `machine_test.go` | Engine tests |
| `keys_test.go` | Keyboard and line-mode tests |

`go test ./...` checks:
* **keyboard controls**: the exact bytes a terminal sends for each key (arrow escape sequences `ESC [ A–D`, Space, Enter as `\r` or `\n`, Backspace, Ctrl+C, Esc) are replayed through the same decoder and screens the program uses. The tests cover each control (step, back, reset, run, play/pause, any key pausing, speed limits, table toggle, help, new input, menu, quit), typing an input with Backspace, and complete menu → input → run → menu sessions in both key mode and line mode;
* each machine against Go's `regexp` engine on **every** input string up to length 12 (8,191 binary strings per machine), and that each run halts within |w| + 1 steps (accepts on exactly step |w| + 1);
* stepping forward and back, and resetting to step 0;
* input validation (bad symbols, the blank, the length bound, the empty string);
* that a non-deterministic or non-total δ is refused at load time;
* the step limit, the tape limit, and the left-edge rule.
