//go:build windows

package agent

import (
	"errors"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	maxClipRunes  = 64 * 1024
)

var (
	cbUser32               = syscall.NewLazyDLL("user32.dll")
	cbKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard      = cbUser32.NewProc("OpenClipboard")
	procCloseClipboard     = cbUser32.NewProc("CloseClipboard")
	procEmptyClipboard     = cbUser32.NewProc("EmptyClipboard")
	procGetClipboardData   = cbUser32.NewProc("GetClipboardData")
	procSetClipboardData   = cbUser32.NewProc("SetClipboardData")
	procIsClipboardFmtAv   = cbUser32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc        = cbKernel32.NewProc("GlobalAlloc")
	procGlobalLock         = cbKernel32.NewProc("GlobalLock")
	procGlobalUnlock       = cbKernel32.NewProc("GlobalUnlock")
	procGlobalFree         = cbKernel32.NewProc("GlobalFree")
)

func clipboardSyncSupported() bool { return true }

// ReadOSClipboard reads UTF-8 text from the Windows clipboard using pure Win32 syscalls (zero CGo).
func ReadOSClipboard() (string, error) {
	avail, _, _ := procIsClipboardFmtAv.Call(cfUnicodeText)
	if avail == 0 {
		return "", nil
	}
	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return "", errors.New("clipboard busy")
	}
	defer procCloseClipboard.Call()

	hMem, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return "", nil
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return "", errors.New("GlobalLock failed")
	}
	defer procGlobalUnlock.Call(hMem)

	// Scan NUL-terminated UTF-16 buffer safely bounded by maxClipRunes.
	u16 := unsafe.Slice((*uint16)(rawPtr(ptr)), maxClipRunes)
	n := 0
	for n < len(u16) && u16[n] != 0 {
		n++
	}
	return string(utf16.Decode(u16[:n])), nil
}

// WriteOSClipboard writes UTF-8 text into the Windows clipboard using pure Win32 syscalls (zero CGo).
func WriteOSClipboard(text string) error {
	encoded := utf16.Encode([]rune(text))
	if len(encoded) > maxClipRunes-1 {
		encoded = encoded[:maxClipRunes-1]
	}
	encoded = append(encoded, 0)
	byteLen := uintptr(len(encoded) * 2)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return errors.New("clipboard busy")
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return errors.New("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return errors.New("GlobalLock failed")
	}
	dst := unsafe.Slice((*uint16)(rawPtr(ptr)), len(encoded))
	copy(dst, encoded)
	procGlobalUnlock.Call(hMem)

	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return errors.New("SetClipboardData failed")
	}
	return nil
}
