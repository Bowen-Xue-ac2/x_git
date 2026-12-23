package console

import (
	"os"

	prompt "github.com/c-bata/go-prompt"
	"golang.org/x/sys/windows"
)

func init() {
	newPromptWriter = func() prompt.ConsoleWriter {
		return &menuWriter{ConsoleWriter: prompt.NewStdoutWriter(), column: stdoutColumn}
	}
}

func stdoutColumn() int {
	var info windows.ConsoleScreenBufferInfo
	if windows.GetConsoleScreenBufferInfo(windows.Handle(os.Stdout.Fd()), &info) != nil {
		return 0
	}
	return int(info.CursorPosition.X)
}

// go-prompt reserves menu space with paired IND and RI sequences. The
// Windows fallback ignores both, so CursorDown clips at the bottom and
// CursorUp then walks into the previous command's output on every redraw.
type menuWriter struct {
	prompt.ConsoleWriter
	column  func() int
	rows, x int
}

func (w *menuWriter) ScrollDown() {
	if w.rows == 0 {
		// Measure the rendered column once, including wide and wrapped text.
		_ = w.Flush()
		w.x = w.column()
	}
	w.WriteRaw([]byte("\r\n"))
	w.rows++
}

func (w *menuWriter) ScrollUp() {
	if w.rows == 0 {
		return
	}
	w.CursorUp(1)
	w.rows--
	if w.rows == 0 && w.x > 0 {
		w.CursorForward(w.x)
	}
}
