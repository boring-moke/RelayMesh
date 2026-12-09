//go:build !windows

package agent

import (
	"bytes"
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

func clipboardSyncSupported() bool {
	if runtime.GOOS == "darwin" {
		return true
	}
	if runtime.GOOS == "linux" {
		for _, bin := range []string{"wl-paste", "xclip", "xsel"} {
			if _, err := exec.LookPath(bin); err == nil {
				return true
			}
		}
	}
	return false
}

// ReadOSClipboard reads clipboard text on macOS / Linux.
func ReadOSClipboard() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("pbpaste").Output()
		if err != nil {
			return "", err
		}
		return string(out), nil
	case "linux":
		if p, err := exec.LookPath("wl-paste"); err == nil {
			out, err := exec.Command(p, "-n").Output()
			return string(out), err
		}
		if p, err := exec.LookPath("xclip"); err == nil {
			out, err := exec.Command(p, "-o", "-selection", "clipboard").Output()
			return string(out), err
		}
		if p, err := exec.LookPath("xsel"); err == nil {
			out, err := exec.Command(p, "--clipboard", "--output").Output()
			return string(out), err
		}
		return "", errors.New("no linux clipboard tool installed")
	default:
		return "", errors.New("clipboard unsupported on " + runtime.GOOS)
	}
}

// WriteOSClipboard writes clipboard text on macOS / Linux.
func WriteOSClipboard(text string) error {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run()
	case "linux":
		var cmd *exec.Cmd
		if p, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command(p)
		} else if p, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command(p, "-i", "-selection", "clipboard")
		} else if p, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command(p, "--clipboard", "--input")
		} else {
			return errors.New("no linux clipboard tool installed")
		}
		cmd.Stdin = bytes.NewBufferString(text)
		return cmd.Run()
	default:
		return errors.New("clipboard unsupported on " + runtime.GOOS)
	}
}
