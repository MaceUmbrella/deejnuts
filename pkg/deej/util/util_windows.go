package util

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"github.com/mitchellh/go-ps"
)

const (
	getCurrentWindowInternalCooldown = time.Millisecond * 350
)

var (
	// currentWindowLock guards the cache below and enumChildResult: several threads ask for the window in front
	currentWindowLock sync.Mutex

	// enumChildResult collects the names found by enumChildCallback during one EnumChildWindows call
	enumChildResult []string

	// enumChildCallback is called for each child window of the foreground window. a child window that belongs
	// to another process (UWP apps, launchers) adds that process's name
	enumChildCallback = syscall.NewCallback(func(childHWND uintptr, ownerPID *uint32) uintptr {
		var childPID uint32
		win.GetWindowThreadProcessId(win.HWND(childHWND), &childPID)
		if childPID != *ownerPID {
			// warning: this can silently fail, needs to be tested more thoroughly and possibly reverted in the future
			if actualProcess, err := ps.FindProcess(int(childPID)); err == nil && actualProcess != nil {
				enumChildResult = append(enumChildResult, actualProcess.Executable())
			}
		}
		return 1 // keep iterating
	})

	lastGetCurrentWindowResult []string
	lastGetCurrentWindowCall   = time.Now()
)

func getCurrentWindowProcessNames() ([]string, error) {
	currentWindowLock.Lock()
	defer currentWindowLock.Unlock()

	// apply an internal cooldown on this function to avoid calling windows API functions too frequently.
	// return a cached value during that cooldown
	now := time.Now()
	if lastGetCurrentWindowCall.Add(getCurrentWindowInternalCooldown).After(now) {
		return lastGetCurrentWindowResult, nil
	}

	lastGetCurrentWindowCall = now

	// the logic of this implementation is a bit convoluted because of the way UWP apps
	// (also known as "modern win 10 apps" or "microsoft store apps") work.
	// these are rendered in a parent container by the name of ApplicationFrameHost.exe.
	// when windows's GetForegroundWindow is called, it returns the window owned by that parent process.
	// so whenever we get that, we need to go and look through its child windows until we find one with a different PID.
	// this behavior is most common with UWP, but it actually applies to any "container" process:
	// an acceptable approach is to return a slice of possible process names that could be the "right" one, looking
	// them up is fairly cheap and covers the most bases for apps that hide their audio-playing inside another process
	// (like steam, and the league client, and any UWP app)

	result := []string{}

	// get the current foreground window
	hwnd := win.GetForegroundWindow()
	var ownerPID uint32

	// get its PID and put it in our window info struct
	win.GetWindowThreadProcessId(hwnd, &ownerPID)

	// check for system PID (0)
	if ownerPID == 0 {
		return nil, nil
	}

	// find the process name corresponding to the parent PID
	process, err := ps.FindProcess(int(ownerPID))
	if err != nil {
		return nil, fmt.Errorf("get parent process for pid %d: %w", ownerPID, err)
	}
	if process == nil {
		// go-ps returns no process and no error when the process has just ended
		return nil, nil
	}

	// add it to our result slice
	result = append(result, process.Executable())

	// iterate its child windows, adding their names too
	// the callback is made once (enumChildCallback): Go allows only about 2000 callbacks per program, and making
	// one per call crashed deej after enough calls. it appends to enumChildResult under currentWindowLock
	enumChildResult = result
	win.EnumChildWindows(hwnd, enumChildCallback, (uintptr)(unsafe.Pointer(&ownerPID)))
	result = enumChildResult
	enumChildResult = nil

	// cache & return whichever executable names we ended up with
	lastGetCurrentWindowResult = result
	return result, nil
}

// foregroundWindowID returns the handle of the window in front (cheap: no process lookup)
func foregroundWindowID() uintptr {
	return uintptr(win.GetForegroundWindow())
}
