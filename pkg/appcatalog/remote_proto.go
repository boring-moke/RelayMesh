package appcatalog

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxRemoteFrameBytes caps a single built-in remote desktop/shell JSON frame (4 MB).
const MaxRemoteFrameBytes = 4 * 1024 * 1024

// RemoteDesktopMsg is exchanged bidirectionally over a StreamKindAppTunnel stream
// for the built-in Remote Desktop Control application (builtin-remote-desktop, port=0).
type RemoteDesktopMsg struct {
	Type string `json:"type"`
	// Supported message types:
	//   Auth & Lifecycle: "auth_challenge" | "auth_response" | "auth_ok" | "auth_failed" | "revoked"
	//   Video & State:    "frame" | "info" | "error" | "config" | "refresh"
	//   Input & IME:      "mouse_move" | "mouse_down" | "mouse_up" | "mouse_click" | "mouse_dblclick" | "mouse_wheel" | "key_tap" | "text" | "ime_commit"
	//   Clipboard:        "clipboard_set" | "clipboard_sync"
	//   Audio Sync:       "audio_config" | "audio_pcm"

	// Auth handshake fields
	Nonce      string `json:"nonce,omitempty"`
	DeviceCode string `json:"deviceCode,omitempty"`
	AuthProof  string `json:"authProof,omitempty"`
	ExpiresAt  int64  `json:"expiresAt,omitempty"`
	Reason     string `json:"reason,omitempty"`

	// Video frame fields
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Format   string `json:"format,omitempty"` // "jpeg" | "pcm_s16le"
	Data     string `json:"data,omitempty"`   // base64-encoded JPEG frame or PCM audio chunk
	Quality  int    `json:"quality,omitempty"`
	FPS      int    `json:"fps,omitempty"`
	MaxWidth int    `json:"maxWidth,omitempty"`
	Session0 bool   `json:"session0,omitempty"`
	OS       string `json:"os,omitempty"`

	// Pointer, keyboard, IME & clipboard fields
	X             float64 `json:"x,omitempty"`
	Y             float64 `json:"y,omitempty"`
	Button        string  `json:"button,omitempty"` // "left" | "right" | "middle"
	DeltaY        int     `json:"deltaY,omitempty"`
	Key           string  `json:"key,omitempty"`
	Text          string  `json:"text,omitempty"`
	Ctrl          bool    `json:"ctrl,omitempty"`
	Alt           bool    `json:"alt,omitempty"`
	Shift         bool    `json:"shift,omitempty"`
	Meta          bool    `json:"meta,omitempty"`
	ClipboardSync *bool   `json:"clipboardSync,omitempty"`
	AutoPaste     bool    `json:"autoPaste,omitempty"`

	// Audio streaming fields
	AudioEnabled *bool `json:"audioEnabled,omitempty"`
	SampleRate   int   `json:"sampleRate,omitempty"`
	Channels     int   `json:"channels,omitempty"`

	Message string `json:"message,omitempty"`
	Ts      int64  `json:"ts,omitempty"`
}

// RemoteShellMsg is exchanged bidirectionally over a StreamKindAppTunnel stream
// for the separate built-in Remote Command Shell application (builtin-remote-shell, port=0).
type RemoteShellMsg struct {
	Type       string `json:"type"` // "auth_challenge" | "auth_response" | "auth_ok" | "auth_failed" | "revoked" | "ready" | "input" | "output" | "error" | "exit"
	Nonce      string `json:"nonce,omitempty"`
	DeviceCode string `json:"deviceCode,omitempty"`
	AuthProof  string `json:"authProof,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Shell      string `json:"shell,omitempty"`
	OS         string `json:"os,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	Stream     string `json:"stream,omitempty"` // "stdout" | "stderr"
	Data       string `json:"data,omitempty"`
	Code       int    `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
}

// WriteLargeJSONFrame writes a 4-byte length-prefixed JSON frame up to MaxRemoteFrameBytes.
func WriteLargeJSONFrame(w io.Writer, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal remote frame: %w", err)
	}
	if len(payload) > MaxRemoteFrameBytes {
		return errors.New("remote frame exceeds maximum size")
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(payload)
	return err
}

// ReadLargeJSONFrame reads a 4-byte length-prefixed JSON frame up to MaxRemoteFrameBytes.
func ReadLargeJSONFrame(r io.Reader, out any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > MaxRemoteFrameBytes {
		return fmt.Errorf("invalid remote frame length: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, out)
}
