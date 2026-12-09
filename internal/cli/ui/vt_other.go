//go:build !windows

package ui

import "os"

// enableVT: a terminal that is not a Windows console takes the codes as it is.
func enableVT(*os.File) bool { return true }
