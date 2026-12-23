package console

import (
	"testing"

	prompt "github.com/c-bata/go-prompt"
)

// Model the legacy Windows writer: IND/RI are ignored, cursor-down
// saturates at the bottom, and only a line feed scrolls the screen.
type screen struct {
	prompt.ConsoleWriter
	x, y, panel int
}

func (s *screen) Flush() error        { return nil }
func (s *screen) ScrollDown()         {}
func (s *screen) ScrollUp()           {}
func (s *screen) CursorForward(n int) { s.x += n }
func (s *screen) CursorDown(n int)    { s.y = min(23, s.y+n) }
func (s *screen) CursorUp(n int)      { s.y = max(0, s.y-n) }
func (s *screen) WriteRaw(b []byte) {
	for _, v := range b {
		switch v {
		case '\r':
			s.x = 0
		case '\n':
			if s.y == 23 {
				s.panel--
			} else {
				s.y++
			}
		}
	}
}

func TestMenuAtBottom(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		s := &screen{y: 23, panel: 22}
		var w prompt.ConsoleWriter = s
		if !legacy {
			w = &menuWriter{ConsoleWriter: s, column: func() int { return s.x }}
		}
		for i := 0; i < 100; i++ {
			x := i * 13 % 80
			s.x = x
			n := 1 + i%7
			for j := 0; j < n; j++ {
				w.ScrollDown()
			}
			for j := 0; j < n; j++ {
				w.ScrollUp()
			}
			for j := 0; j < n; j++ {
				w.CursorDown(1)
			}
			w.CursorUp(n)
			if legacy {
				if s.y > s.panel {
					t.Fatal("expected original cursor drift")
				}
				break
			}
			if s.y != s.panel+1 || s.x != x {
				t.Fatalf("redraw %d: cursor (%d,%d), panel ends on %d", i, s.x, s.y, s.panel)
			}
		}
	}
}
