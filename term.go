package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// KeyCode identifies a decoded key press.
type KeyCode int

const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyBackspace
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyEsc
	KeyInterrupt // Ctrl+C
	KeyEOF       // input closed (Ctrl+D, or the end of piped input)
)

// Key is one key press.
type Key struct {
	Code KeyCode
	Rune rune
}

// Is reports whether k is a printable key equal to one of rs.
func (k Key) Is(rs ...rune) bool {
	if k.Code != KeyRune {
		return false
	}
	for _, r := range rs {
		if k.Rune == r {
			return true
		}
	}
	return false
}

// Terminal decodes stdin into key presses.
//
// In raw mode (macOS/Linux with an interactive terminal) every key press is
// delivered immediately, without Enter, and is not echoed. Otherwise
// (Windows, piped input, or -linemode) the terminal stays in line mode: a
// command is typed and confirmed with Enter.
type Terminal struct {
	Raw     bool
	keys    chan Key
	restore func()
}

// NewTerminal starts reading stdin. If wantRaw is true it tries to switch the
// terminal to raw mode; Close must then be called to restore it.
func NewTerminal(wantRaw bool) *Terminal {
	t := &Terminal{keys: make(chan Key, 128), restore: func() {}}
	if wantRaw {
		if restore, ok := enableRaw(); ok {
			t.Raw = true
			t.restore = restore
		}
	}
	go t.decode(os.Stdin)
	return t
}

// newScriptedTerminal decodes keys from r instead of stdin (used by tests to
// replay key presses or typed lines).
func newScriptedTerminal(raw bool, r io.Reader) *Terminal {
	t := &Terminal{Raw: raw, keys: make(chan Key, 128), restore: func() {}}
	go t.decode(r)
	return t
}

// Close restores the terminal's original mode. It is safe to call more than once.
func (t *Terminal) Close() {
	t.restore()
	t.restore = func() {}
}

// decode turns the byte stream from r into key presses on t.keys and closes
// the channel at end of input.
func (t *Terminal) decode(r io.Reader) {
	br := bufio.NewReader(r)
	for {
		c, _, err := br.ReadRune()
		if err != nil {
			close(t.keys)
			return
		}
		switch c {
		case '\r':
			// Line mode on Windows sends "\r\n": swallow the \n.
			if br.Buffered() > 0 {
				if b, err := br.Peek(1); err == nil && b[0] == '\n' {
					br.ReadByte()
				}
			}
			t.keys <- Key{Code: KeyEnter}
		case '\n':
			t.keys <- Key{Code: KeyEnter}
		case 127, 8:
			t.keys <- Key{Code: KeyBackspace}
		case 3:
			t.keys <- Key{Code: KeyInterrupt}
		case 4:
			t.keys <- Key{Code: KeyEOF}
		case 27:
			// Arrow keys arrive as ESC [ A..D (or ESC O A..D) in a single read.
			if br.Buffered() >= 2 {
				if b, err := br.Peek(2); err == nil && (b[0] == '[' || b[0] == 'O') {
					code := KeyEsc
					switch b[1] {
					case 'A':
						code = KeyUp
					case 'B':
						code = KeyDown
					case 'C':
						code = KeyRight
					case 'D':
						code = KeyLeft
					}
					if code != KeyEsc {
						br.Discard(2)
						t.keys <- Key{Code: code}
						continue
					}
				}
			}
			t.keys <- Key{Code: KeyEsc}
		default:
			t.keys <- Key{Code: KeyRune, Rune: c}
		}
	}
}

// Next blocks until the next key press.
func (t *Terminal) Next() Key {
	k, ok := <-t.keys
	if !ok {
		return Key{Code: KeyEOF}
	}
	return k
}

// Poll waits up to d for a key press. ok is false on timeout.
func (t *Terminal) Poll(d time.Duration) (k Key, ok bool) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case k, open := <-t.keys:
		if !open {
			return Key{Code: KeyEOF}, true
		}
		return k, true
	case <-timer.C:
		return Key{}, false
	}
}

// Drain discards keys that are already waiting (for example keys pressed while
// an animation was running), so they do not trigger later commands by surprise.
func (t *Terminal) Drain() {
	if !t.Raw {
		return // in line mode, queued input may be a script's next command: keep it
	}
	for {
		select {
		case _, ok := <-t.keys:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// ReadLine reads a line of text. ok is false on Ctrl+C or end of input.
// In raw mode it echoes typed characters and handles Backspace itself.
func (t *Terminal) ReadLine(prompt string) (line string, ok bool) {
	fmt.Print(prompt)
	var buf []rune
	for {
		k := t.Next()
		switch k.Code {
		case KeyEOF, KeyInterrupt:
			fmt.Println()
			return "", false
		case KeyEnter:
			if t.Raw {
				fmt.Println()
			}
			return string(buf), true
		case KeyBackspace:
			if t.Raw && len(buf) > 0 {
				buf = buf[:len(buf)-1]
				fmt.Print("\b \b")
			}
		case KeyRune:
			buf = append(buf, k.Rune)
			if t.Raw {
				fmt.Print(string(k.Rune))
			}
		}
	}
}

// Command reads one command. In raw mode that is a single key press. In line
// mode it is a typed line: an empty line counts as Enter, otherwise the first
// character is the command key.
func (t *Terminal) Command(prompt string) Key {
	if t.Raw {
		fmt.Print(prompt)
		return t.Next()
	}
	line, ok := t.ReadLine(prompt)
	if !ok {
		return Key{Code: KeyEOF}
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return Key{Code: KeyEnter}
	}
	return Key{Code: KeyRune, Rune: []rune(line)[0]}
}
