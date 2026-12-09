//go:build windows

package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/hashicorp/yamux"
	"golang.org/x/sys/windows/svc"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

var (
	rdUser32                 = syscall.NewLazyDLL("user32.dll")
	rdGdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procGetSystemMetrics     = rdUser32.NewProc("GetSystemMetrics")
	procGetDC                = rdUser32.NewProc("GetDC")
	procReleaseDC            = rdUser32.NewProc("ReleaseDC")
	procSetCursorPos         = rdUser32.NewProc("SetCursorPos")
	procMouseEvent           = rdUser32.NewProc("mouse_event")
	procKeybdEvent           = rdUser32.NewProc("keybd_event")
	procSendInput            = rdUser32.NewProc("SendInput")
	procCreateCompatibleDC   = rdGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC             = rdGdi32.NewProc("DeleteDC")
	procCreateCompatibleBmp  = rdGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject         = rdGdi32.NewProc("SelectObject")
	procDeleteObject         = rdGdi32.NewProc("DeleteObject")
	procBitBlt               = rdGdi32.NewProc("BitBlt")
	procGetDIBits            = rdGdi32.NewProc("GetDIBits")
)

const (
	smCxScreen = 0
	smCyScreen = 1
	srccopy    = 0x00CC0020
	captureBlt = 0x40000000

	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	mouseEventWheel      = 0x0800

	keyEventKeyUp   = 0x0002
	keyEventUnicode = 0x0004
	inputKeyboard   = 1
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type keyboardInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type winInput struct {
	Type uint32
	_    uint32
	Ki   keyboardInput
	_    [8]byte
}

func captureWindowsScreenJPEG(maxWidth, quality int) ([]byte, int, int, error) {
	if maxWidth < 320 {
		maxWidth = 1280
	}
	if maxWidth > 1920 {
		maxWidth = 1920
	}
	if quality < 25 || quality > 90 {
		quality = 62
	}

	wRet, _, _ := procGetSystemMetrics.Call(smCxScreen)
	hRet, _, _ := procGetSystemMetrics.Call(smCyScreen)
	srcW, srcH := int(wRet), int(hRet)
	if srcW <= 0 || srcH <= 0 {
		return nil, 0, 0, errors.New("unable to query desktop resolution")
	}

	hScreenDC, _, _ := procGetDC.Call(0)
	if hScreenDC == 0 {
		return nil, srcW, srcH, errors.New("GetDC(0) failed")
	}
	defer procReleaseDC.Call(0, hScreenDC)

	hMemDC, _, _ := procCreateCompatibleDC.Call(hScreenDC)
	if hMemDC == 0 {
		return nil, srcW, srcH, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hMemDC)

	hBmp, _, _ := procCreateCompatibleBmp.Call(hScreenDC, uintptr(srcW), uintptr(srcH))
	if hBmp == 0 {
		return nil, srcW, srcH, errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(hMemDC, hBmp)
	defer procSelectObject.Call(hMemDC, oldObj)

	ok, _, _ := procBitBlt.Call(hMemDC, 0, 0, uintptr(srcW), uintptr(srcH), hScreenDC, 0, 0, srccopy|captureBlt)
	if ok == 0 {
		return nil, srcW, srcH, errors.New("BitBlt failed (likely Session 0 or UAC secure desktop)")
	}

	bi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(srcW),
		BiHeight:      -int32(srcH), // top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0, // BI_RGB
	}
	bgra := make([]byte, srcW*srcH*4)
	lines, _, _ := procGetDIBits.Call(
		hMemDC,
		hBmp,
		0,
		uintptr(srcH),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bi)),
		0,
	)
	if lines == 0 {
		return nil, srcW, srcH, errors.New("GetDIBits returned 0 scanlines")
	}

	dstW, dstH := srcW, srcH
	if srcW > maxWidth {
		dstW = maxWidth
		dstH = (srcH * maxWidth) / srcW
		if dstH < 1 {
			dstH = 1
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	nonZero := false
	for y := 0; y < dstH; y++ {
		sy := (y * srcH) / dstH
		srcRow := sy * srcW * 4
		dstRow := y * img.Stride
		for x := 0; x < dstW; x++ {
			sx := (x * srcW) / dstW
			si := srcRow + sx*4
			di := dstRow + x*4
			b, g, r := bgra[si], bgra[si+1], bgra[si+2]
			if !nonZero && (b|g|r) != 0 {
				nonZero = true
			}
			img.Pix[di] = r
			img.Pix[di+1] = g
			img.Pix[di+2] = b
			img.Pix[di+3] = 255
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, srcW, srcH, err
	}
	if !nonZero {
		return buf.Bytes(), srcW, srcH, errors.New("session0_blank")
	}
	return buf.Bytes(), srcW, srcH, nil
}

func moveCursorNorm(nx, ny float64) {
	wRet, _, _ := procGetSystemMetrics.Call(smCxScreen)
	hRet, _, _ := procGetSystemMetrics.Call(smCyScreen)
	w, h := int(wRet), int(hRet)
	if w <= 0 || h <= 0 {
		return
	}
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}
	x := int(nx * float64(w-1))
	y := int(ny * float64(h-1))
	procSetCursorPos.Call(uintptr(x), uintptr(y))
}

func mouseFlagsForButton(button string) (down, up uintptr) {
	switch strings.ToLower(button) {
	case "right":
		return mouseEventRightDown, mouseEventRightUp
	case "middle":
		return mouseEventMiddleDown, mouseEventMiddleUp
	default:
		return mouseEventLeftDown, mouseEventLeftUp
	}
}

func sendUnicodeUnit(u uint16) {
	var inputs [2]winInput
	inputs[0] = winInput{
		Type: inputKeyboard,
		Ki: keyboardInput{
			WScan:   u,
			DwFlags: keyEventUnicode,
		},
	}
	inputs[1] = winInput{
		Type: inputKeyboard,
		Ki: keyboardInput{
			WScan:   u,
			DwFlags: keyEventUnicode | keyEventKeyUp,
		},
	}
	procSendInput.Call(2, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

func sendUnicodeRune(r rune) {
	if r == '\n' {
		sendVirtualKeyTap(0x0D, false, false, false, false)
		return
	}
	if r == '\r' {
		return
	}
	if r <= 0xFFFF {
		sendUnicodeUnit(uint16(r))
		return
	}
	r1, r2 := utf16.EncodeRune(r)
	if r1 != 0xFFFD && r2 != 0xFFFD {
		sendUnicodeUnit(uint16(r1))
		sendUnicodeUnit(uint16(r2))
	}
}

func mapDOMKeyToVK(key string) (byte, bool) {
	switch key {
	case "Enter":
		return 0x0D, true
	case "Backspace":
		return 0x08, true
	case "Tab":
		return 0x09, true
	case "Escape":
		return 0x1B, true
	case " ":
		return 0x20, true
	case "Delete":
		return 0x2E, true
	case "Insert":
		return 0x2D, true
	case "Home":
		return 0x24, true
	case "End":
		return 0x23, true
	case "PageUp":
		return 0x21, true
	case "PageDown":
		return 0x22, true
	case "ArrowLeft":
		return 0x25, true
	case "ArrowUp":
		return 0x26, true
	case "ArrowRight":
		return 0x27, true
	case "ArrowDown":
		return 0x28, true
	case "Meta", "OS":
		return 0x5B, true
	case "F1":
		return 0x70, true
	case "F2":
		return 0x71, true
	case "F3":
		return 0x72, true
	case "F4":
		return 0x73, true
	case "F5":
		return 0x74, true
	case "F6":
		return 0x75, true
	case "F7":
		return 0x76, true
	case "F8":
		return 0x77, true
	case "F9":
		return 0x78, true
	case "F10":
		return 0x79, true
	case "F11":
		return 0x7A, true
	case "F12":
		return 0x7B, true
	}
	if len(key) == 1 {
		ch := strings.ToUpper(key)[0]
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			return ch, true
		}
	}
	return 0, false
}

func sendVirtualKeyTap(vk byte, ctrl, alt, shift, meta bool) {
	if ctrl {
		procKeybdEvent.Call(0x11, 0, 0, 0)
	}
	if alt {
		procKeybdEvent.Call(0x12, 0, 0, 0)
	}
	if shift {
		procKeybdEvent.Call(0x10, 0, 0, 0)
	}
	if meta {
		procKeybdEvent.Call(0x5B, 0, 0, 0)
	}
	if vk != 0 {
		procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
		procKeybdEvent.Call(uintptr(vk), 0, keyEventKeyUp, 0)
	}
	if meta {
		procKeybdEvent.Call(0x5B, 0, keyEventKeyUp, 0)
	}
	if shift {
		procKeybdEvent.Call(0x10, 0, keyEventKeyUp, 0)
	}
	if alt {
		procKeybdEvent.Call(0x12, 0, keyEventKeyUp, 0)
	}
	if ctrl {
		procKeybdEvent.Call(0x11, 0, keyEventKeyUp, 0)
	}
}

func applyWindowsRemoteInput(msg appcatalog.RemoteDesktopMsg) {
	switch msg.Type {
	case "mouse_move":
		moveCursorNorm(msg.X, msg.Y)
	case "mouse_down":
		moveCursorNorm(msg.X, msg.Y)
		down, _ := mouseFlagsForButton(msg.Button)
		procMouseEvent.Call(down, 0, 0, 0, 0)
	case "mouse_up":
		moveCursorNorm(msg.X, msg.Y)
		_, up := mouseFlagsForButton(msg.Button)
		procMouseEvent.Call(up, 0, 0, 0, 0)
	case "mouse_click":
		moveCursorNorm(msg.X, msg.Y)
		down, up := mouseFlagsForButton(msg.Button)
		procMouseEvent.Call(down, 0, 0, 0, 0)
		procMouseEvent.Call(up, 0, 0, 0, 0)
	case "mouse_dblclick":
		moveCursorNorm(msg.X, msg.Y)
		down, up := mouseFlagsForButton(msg.Button)
		procMouseEvent.Call(down, 0, 0, 0, 0)
		procMouseEvent.Call(up, 0, 0, 0, 0)
		time.Sleep(40 * time.Millisecond)
		procMouseEvent.Call(down, 0, 0, 0, 0)
		procMouseEvent.Call(up, 0, 0, 0, 0)
	case "mouse_wheel":
		moveCursorNorm(msg.X, msg.Y)
		delta := -msg.DeltaY
		if delta == 0 {
			return
		}
		procMouseEvent.Call(mouseEventWheel, 0, 0, uintptr(int32(delta)), 0)
	case "key_tap":
		if !msg.Ctrl && !msg.Alt && !msg.Meta && len([]rune(msg.Key)) == 1 {
			for _, r := range msg.Key {
				sendUnicodeRune(r)
			}
			return
		}
		if vk, ok := mapDOMKeyToVK(msg.Key); ok {
			sendVirtualKeyTap(vk, msg.Ctrl, msg.Alt, msg.Shift, msg.Meta)
		}
	case "text", "ime_commit":
		for _, r := range msg.Text {
			sendUnicodeRune(r)
		}
	}
}

func (a *Agent) serveRemoteDesktop(ctx context.Context, stream *yamux.Stream) {
	var writeMu sync.Mutex
	sendMsg := func(m appcatalog.RemoteDesktopMsg) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return appcatalog.WriteLargeJSONFrame(stream, &m)
	}

	// Step 1: Mandatory end-to-end Device Code + Rotating Passcode HMAC challenge-response.
	if err := a.verifyRemoteDesktopAuth(ctx, stream, sendMsg); err != nil {
		return
	}

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Step 2: Register session so Node-side revocation immediately cuts stream cleanly.
	_, unregister := a.sessions.Register(
		appcatalog.AppBuiltinRemoteDesk,
		true,
		cancel,
		stream,
		func(reason string) {
			_ = sendMsg(appcatalog.RemoteDesktopMsg{
				Type:    "revoked",
				Reason:  reason,
				Message: reason,
				Ts:      time.Now().UnixMilli(),
			})
		},
	)
	defer unregister()
	defer func() {
		if a.creds.ShouldRotateAfterSession() {
			a.RotateRemotePasscode("远程桌面会话结束自动刷新")
		}
	}()

	a.telemetry.addLog("info", "已建立加密远程桌面控制会话 (builtin-remote-desktop)")
	defer a.telemetry.addLog("info", "内置远程桌面控制会话已结束")

	isSvc, _ := svc.IsWindowsService()
	wRet, _, _ := procGetSystemMetrics.Call(smCxScreen)
	hRet, _, _ := procGetSystemMetrics.Call(smCyScreen)
	clipEnabled := clipboardSyncSupported()
	audioDefault := false
	infoMsg := appcatalog.RemoteDesktopMsg{
		Type:          "info",
		Width:         int(wRet),
		Height:        int(hRet),
		OS:            runtime.GOOS,
		Session0:      isSvc,
		ClipboardSync: &clipEnabled,
		AudioEnabled:  &audioDefault,
	}
	if isSvc {
		infoMsg.Message = "当前远端以 Windows Session 0 系统服务运行，受系统安全隔离限制无法抓取交互桌面画面；请切换至「系统 RDP (3389) 直连」，或在远端 RelayMesh Node 界面使用「免管理员独立后台模式」运行以启用内置桌面抓屏控制。"
	}
	if err := sendMsg(infoMsg); err != nil {
		return
	}

	var quality atomic.Int32
	var fps atomic.Int32
	var maxWidth atomic.Int32
	var clipboardSync atomic.Bool
	quality.Store(62)
	fps.Store(5)
	maxWidth.Store(1280)
	clipboardSync.Store(clipEnabled)

	// Shared clipboard echo-suppression state.
	var clipMu sync.Mutex
	lastClipText, _ := ReadOSClipboard()
	setRemoteClipboard := func(txt string, autoPaste bool) {
		clipMu.Lock()
		lastClipText = txt
		clipMu.Unlock()
		if err := WriteOSClipboard(txt); err != nil {
			a.telemetry.addLog("warn", "写入远端剪贴板失败: "+err.Error())
			return
		}
		if autoPaste {
			time.Sleep(35 * time.Millisecond)
			sendVirtualKeyTap('V', true, false, false, false)
		}
	}

	// Background OS clipboard watcher (Node -> Master sync).
	go func() {
		ticker := time.NewTicker(650 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-sessCtx.Done():
				return
			case <-ticker.C:
				if !clipboardSync.Load() {
					continue
				}
				txt, err := ReadOSClipboard()
				if err != nil || txt == "" {
					continue
				}
				clipMu.Lock()
				changed := txt != lastClipText
				if changed {
					lastClipText = txt
				}
				clipMu.Unlock()
				if changed {
					_ = sendMsg(appcatalog.RemoteDesktopMsg{
						Type: "clipboard_sync",
						Text: txt,
						Ts:   time.Now().UnixMilli(),
					})
				}
			}
		}
	}()

	// Synchronized system audio lifecycle controller (WASAPI Loopback).
	var audioMu sync.Mutex
	var audioCancel context.CancelFunc
	stopAudio := func() {
		audioMu.Lock()
		if audioCancel != nil {
			audioCancel()
			audioCancel = nil
		}
		audioMu.Unlock()
	}
	defer stopAudio()

	setAudioEnabled := func(enable bool) {
		audioMu.Lock()
		if !enable {
			if audioCancel != nil {
				audioCancel()
				audioCancel = nil
			}
			audioMu.Unlock()
			return
		}
		if audioCancel != nil {
			audioMu.Unlock()
			return
		}
		aCtx, aCancel := context.WithCancel(sessCtx)
		audioCancel = aCancel
		audioMu.Unlock()

		go func() {
			a.telemetry.addLog("info", "已开启远端系统声音实时同步 (WASAPI 24kHz PCM)")
			err := streamSystemAudioPCM(aCtx, func(pcm []byte, rate, ch int) error {
				a.telemetry.rxBytes.Add(int64(len(pcm)))
				return sendMsg(appcatalog.RemoteDesktopMsg{
					Type:       "audio_pcm",
					Format:     "pcm_s16le",
					SampleRate: rate,
					Channels:   ch,
					Data:       base64.StdEncoding.EncodeToString(pcm),
					Ts:         time.Now().UnixMilli(),
				})
			})
			audioMu.Lock()
			if audioCancel != nil {
				audioCancel = nil
			}
			audioMu.Unlock()
			if err != nil && aCtx.Err() == nil {
				a.telemetry.addLog("warn", "远端音频同步不可用: "+err.Error())
				disabled := false
				_ = sendMsg(appcatalog.RemoteDesktopMsg{
					Type:         "audio_config",
					AudioEnabled: &disabled,
					Message:      "远端音频同步不可用: " + err.Error(),
				})
			}
		}()
	}

	refreshCh := make(chan struct{}, 1)
	triggerRefresh := func() {
		go func() {
			time.Sleep(60 * time.Millisecond)
			select {
			case refreshCh <- struct{}{}:
			default:
			}
		}()
	}

	// Reader loop for mouse/keyboard/IME/clipboard/audio/config commands from Master Console.
	go func() {
		defer cancel()
		for {
			var cmd appcatalog.RemoteDesktopMsg
			if err := appcatalog.ReadLargeJSONFrame(stream, &cmd); err != nil {
				return
			}
			switch cmd.Type {
			case "config":
				if cmd.Quality >= 25 && cmd.Quality <= 90 {
					quality.Store(int32(cmd.Quality))
				}
				if cmd.FPS >= 1 && cmd.FPS <= 12 {
					fps.Store(int32(cmd.FPS))
				}
				if cmd.MaxWidth >= 480 && cmd.MaxWidth <= 1920 {
					maxWidth.Store(int32(cmd.MaxWidth))
				}
				if cmd.ClipboardSync != nil {
					clipboardSync.Store(*cmd.ClipboardSync)
				}
			case "audio_config":
				if cmd.AudioEnabled != nil {
					setAudioEnabled(*cmd.AudioEnabled)
				}
			case "clipboard_set":
				if cmd.Text != "" {
					setRemoteClipboard(cmd.Text, cmd.AutoPaste)
					if cmd.AutoPaste {
						triggerRefresh()
					}
				}
			case "ime_commit":
				if cmd.Text != "" {
					runes := []rune(cmd.Text)
					if len(runes) > 48 || strings.Contains(cmd.Text, "\n") {
						setRemoteClipboard(cmd.Text, true)
					} else {
						for _, r := range runes {
							sendUnicodeRune(r)
						}
					}
					triggerRefresh()
				}
			case "refresh":
				select {
				case refreshCh <- struct{}{}:
				default:
				}
			default:
				applyWindowsRemoteInput(cmd)
				triggerRefresh()
			}
		}
	}()

	blankWarned := false
	captureAndSend := func() bool {
		if extProvider := a.getExternalScreenProvider(); extProvider != nil {
			jpegBytes, w, h, err := extProvider()
			if err != nil {
				_ = sendMsg(appcatalog.RemoteDesktopMsg{
					Type:    "error",
					Message: err.Error(),
				})
				time.Sleep(time.Second)
				return true
			}
			a.telemetry.rxBytes.Add(int64(len(jpegBytes)))
			err = sendMsg(appcatalog.RemoteDesktopMsg{
				Type:   "frame",
				Width:  w,
				Height: h,
				Format: "jpeg",
				Data:   base64.StdEncoding.EncodeToString(jpegBytes),
				FPS:    int(fps.Load()),
				Ts:     time.Now().UnixMilli(),
			})
			return err == nil
		}
		jpegBytes, w, h, err := captureWindowsScreenJPEG(int(maxWidth.Load()), int(quality.Load()))
		if err != nil {
			if err.Error() == "session0_blank" {
				if !blankWarned {
					blankWarned = true
					_ = sendMsg(appcatalog.RemoteDesktopMsg{
						Type:     "info",
						Width:    w,
						Height:   h,
						OS:       runtime.GOOS,
						Session0: true,
						Message:  "检测到桌面画面全黑（Windows Session 0 服务隔离或锁屏状态）。请切换至「系统 RDP (3389) 直连」，或在远端桌面用户会话中启动独立后台服务以启用实时抓屏控制。",
					})
				}
				if len(jpegBytes) == 0 {
					return true
				}
			} else {
				_ = sendMsg(appcatalog.RemoteDesktopMsg{
					Type:    "error",
					Message: fmt.Sprintf("桌面抓屏失败: %v", err),
				})
				time.Sleep(time.Second)
				return true
			}
		}
		a.telemetry.rxBytes.Add(int64(len(jpegBytes)))
		err = sendMsg(appcatalog.RemoteDesktopMsg{
			Type:   "frame",
			Width:  w,
			Height: h,
			Format: "jpeg",
			Data:   base64.StdEncoding.EncodeToString(jpegBytes),
			FPS:    int(fps.Load()),
			Ts:     time.Now().UnixMilli(),
		})
		return err == nil
	}

	if !captureAndSend() {
		return
	}

	for {
		curFPS := int(fps.Load())
		if curFPS < 1 {
			curFPS = 1
		}
		interval := time.Second / time.Duration(curFPS)
		timer := time.NewTimer(interval)
		select {
		case <-sessCtx.Done():
			timer.Stop()
			return
		case <-refreshCh:
			timer.Stop()
			if !captureAndSend() {
				return
			}
		case <-timer.C:
			if !captureAndSend() {
				return
			}
		}
	}
}
