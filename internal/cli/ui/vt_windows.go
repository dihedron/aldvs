package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableVT switches on the escape codes of a Windows console; false when
// the console does not take them (an old one), so the plain lines are used.
func enableVT(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
