//go:build windows

package browser

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

const (
	swShow          = 5
	swRestore       = 9
	spiGetWorkArea  = 0x0030
	gwOwner         = 4
)

var (
	user32DLL                  = syscall.NewLazyDLL("user32.dll")
	procEnumWindows            = user32DLL.NewProc("EnumWindows")
	procGetWindowThreadProcID  = user32DLL.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible        = user32DLL.NewProc("IsWindowVisible")
	procIsIconic               = user32DLL.NewProc("IsIconic")
	procGetWindow              = user32DLL.NewProc("GetWindow")
	procGetWindowTextLengthW   = user32DLL.NewProc("GetWindowTextLengthW")
	procGetWindowTextW         = user32DLL.NewProc("GetWindowTextW")
	procShowWindow             = user32DLL.NewProc("ShowWindow")
	procSetForegroundWindow    = user32DLL.NewProc("SetForegroundWindow")
	procBringWindowToTop       = user32DLL.NewProc("BringWindowToTop")
	procSystemParametersInfoW  = user32DLL.NewProc("SystemParametersInfoW")
	procMoveWindow             = user32DLL.NewProc("MoveWindow")
)

type win32Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type windowMatch struct {
	hwnd     uintptr
	pid      uint32
	hasTitle bool
}

var (
	enumMu              sync.Mutex
	enumTargetPIDs      map[uint32]struct{}
	enumCollected       []windowMatch
	enumWindowsCallback = syscall.NewCallback(enumWindowsProc)
)

func enumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if _, wanted := enumTargetPIDs[pid]; !wanted {
		return 1
	}

	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	// Skip owned popup/tool windows when picking primary top-level windows.
	owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
	if owner != 0 {
		return 1
	}

	titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
	enumCollected = append(enumCollected, windowMatch{
		hwnd:     hwnd,
		pid:      pid,
		hasTitle: titleLen > 0,
	})
	return 1
}

func findPrimaryWindowsByPIDs(pids []int) map[int]uintptr {
	targetSet := make(map[uint32]struct{}, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			targetSet[uint32(pid)] = struct{}{}
		}
	}
	if len(targetSet) == 0 {
		return nil
	}

	enumMu.Lock()
	enumTargetPIDs = targetSet
	enumCollected = enumCollected[:0]
	_, _, _ = procEnumWindows.Call(enumWindowsCallback, 0)
	matches := make([]windowMatch, len(enumCollected))
	copy(matches, enumCollected)
	enumTargetPIDs = nil
	enumCollected = enumCollected[:0]
	enumMu.Unlock()

	result := make(map[int]uintptr, len(targetSet))
	hasTitleMap := make(map[int]bool, len(targetSet))
	for _, m := range matches {
		pid := int(m.pid)
		if _, exists := result[pid]; !exists {
			result[pid] = m.hwnd
			hasTitleMap[pid] = m.hasTitle
		} else if !hasTitleMap[pid] && m.hasTitle {
			// Prefer a titled window over an untitled helper window.
			result[pid] = m.hwnd
			hasTitleMap[pid] = true
		}
	}
	return result
}

// FocusWindowByPID locates the primary visible top-level window belonging to pid,
// restores it if minimized, and brings it to the foreground.
func FocusWindowByPID(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid %d", pid)
	}
	found := findPrimaryWindowsByPIDs([]int{pid})
	hwnd, ok := found[pid]
	if !ok || hwnd == 0 {
		return fmt.Errorf("no visible top-level window found for pid %d", pid)
	}

	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	return nil
}

// TileWindowsByPIDs queries the primary monitor work area via SystemParametersInfoW(SPI_GETWORKAREA)
// and arranges all visible windows matching the given PIDs into a crisp grid.
func TileWindowsByPIDs(pids []int) error {
	if len(pids) == 0 {
		return nil
	}

	// Preserve caller order while deduplicating.
	ordered := make([]int, 0, len(pids))
	seen := make(map[int]struct{}, len(pids))
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		if _, dup := seen[pid]; dup {
			continue
		}
		seen[pid] = struct{}{}
		ordered = append(ordered, pid)
	}
	if len(ordered) == 0 {
		return nil
	}

	found := findPrimaryWindowsByPIDs(ordered)
	hwnds := make([]uintptr, 0, len(ordered))
	for _, pid := range ordered {
		if hwnd, ok := found[pid]; ok && hwnd != 0 {
			hwnds = append(hwnds, hwnd)
		}
	}
	if len(hwnds) == 0 {
		return nil
	}

	var wa win32Rect
	ok, _, err := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if ok == 0 {
		return fmt.Errorf("SystemParametersInfoW(SPI_GETWORKAREA) failed: %w", err)
	}

	workRect := WindowRect{
		X:      int(wa.Left),
		Y:      int(wa.Top),
		Width:  int(wa.Right - wa.Left),
		Height: int(wa.Bottom - wa.Top),
	}
	rects := ComputeTileRects(workRect, len(hwnds))
	for i, hwnd := range hwnds {
		if i >= len(rects) {
			break
		}
		r := rects[i]
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
		_, _, _ = procMoveWindow.Call(
			hwnd,
			uintptr(int32(r.X)),
			uintptr(int32(r.Y)),
			uintptr(int32(r.Width)),
			uintptr(int32(r.Height)),
			1,
		)
	}
	return nil
}

// GetWindowTitleByPID returns the caption of the primary visible top-level window for pid.
func GetWindowTitleByPID(pid int) string {
	if pid <= 0 {
		return ""
	}
	found := findPrimaryWindowsByPIDs([]int{pid})
	hwnd, ok := found[pid]
	if !ok || hwnd == 0 {
		return ""
	}
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	_, _, _ = procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}
