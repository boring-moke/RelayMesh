//go:build !windows

package browser

// FocusWindowByPID is a graceful no-op on non-Windows platforms.
func FocusWindowByPID(pid int) error {
	return nil
}

// TileWindowsByPIDs is a graceful no-op on non-Windows platforms.
func TileWindowsByPIDs(pids []int) error {
	return nil
}

// GetWindowTitleByPID returns an empty string on non-Windows platforms.
func GetWindowTitleByPID(pid int) string {
	return ""
}
