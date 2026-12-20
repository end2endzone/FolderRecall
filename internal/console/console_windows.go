// Package console provides helpers about the console window that the application is running in.
package console

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

// OwnsConsole returns true when the current process is the only process attached to its console.
// This happens when the console was created for this process, for example when the application is
// launched from a shortcut or from File Explorer. Such a console closes when the process exits.
// When launched from an existing terminal, the shell (cmd.exe, powershell.exe, etc.) is also attached.
func OwnsConsole() bool {
	// The function returns the total number of attached processes, even if the buffer is too small.
	// It returns 0 on failure, such as when there is no console.
	var pids [2]uint32
	count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return count == 1
}

// PauseIfOwned shows a "Press a key to exit" message and waits for a key if the console window is about
// to close with this process. It does nothing when the application is launched from an existing terminal
// or if the standard input or output is redirected, because there might be nobody to press a key.
func PauseIfOwned() {
	stdin := windows.Handle(os.Stdin.Fd())
	stdout := windows.Handle(os.Stdout.Fd())

	// GetConsoleMode() fails if the handle is not a console
	var inMode, outMode uint32
	if windows.GetConsoleMode(stdin, &inMode) != nil || windows.GetConsoleMode(stdout, &outMode) != nil {
		return
	}
	if !OwnsConsole() {
		return
	}

	// Disable line input, echo and CTRL+C processing to get a single key without waiting for ENTER.
	if windows.SetConsoleMode(stdin, 0) != nil {
		return
	}
	defer windows.SetConsoleMode(stdin, inMode)

	// Ignore keys that were pressed before the message is displayed
	windows.FlushConsoleInputBuffer(stdin)

	fmt.Fprint(os.Stdout, "\nPress a key to exit...")

	var char [1]uint16
	var read uint32
	windows.ReadConsole(stdin, &char[0], 1, &read, nil)
}
