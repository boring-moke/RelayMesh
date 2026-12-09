//go:build !windows

package agent

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

func captureUnixScreenJPEG() ([]byte, error) {
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("rm-screen-%d.jpg", time.Now().UnixNano()))
	defer os.Remove(tmp)

	switch runtime.GOOS {
	case "darwin":
		if err := exec.Command("/usr/sbin/screencapture", "-x", "-t", "jpg", tmp).Run(); err != nil {
			return nil, fmt.Errorf("macOS 抓屏失败（请在系统设置→隐私与安全性中开启屏幕录制权限）: %w", err)
		}
		return os.ReadFile(tmp)
	case "linux":
		if path, err := exec.LookPath("scrot"); err == nil {
			if err := exec.Command(path, "-q", "60", tmp).Run(); err == nil {
				return os.ReadFile(tmp)
			}
		}
		if path, err := exec.LookPath("import"); err == nil {
			if err := exec.Command(path, "-window", "root", "-quality", "60", tmp).Run(); err == nil {
				return os.ReadFile(tmp)
			}
		}
		return nil, fmt.Errorf("Linux 无界面或缺少 scrot/ImageMagick，建议切换「系统 VNC (5900) / RDP (3389) 直连」")
	case "android":
		return nil, fmt.Errorf("请在 Android 端 RelayMesh Node 应用中授权「屏幕共享 (MediaProjection)」以推送实时画面")
	case "ios":
		return nil, fmt.Errorf("请在 iPhone/iPad 端 RelayMesh Node 应用中开启「屏幕广播 (ReplayKit)」以推送实时画面")
	default:
		return nil, fmt.Errorf("当前平台 (%s) 不支持内置抓屏，请使用 VNC/RDP 隧道", runtime.GOOS)
	}
}

func (a *Agent) serveRemoteDesktop(ctx context.Context, stream *yamux.Stream) {
	var writeMu sync.Mutex
	sendMsg := func(m appcatalog.RemoteDesktopMsg) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return appcatalog.WriteLargeJSONFrame(stream, &m)
	}

	// Step 1: Mandatory end-to-end Device Code + Rotating Passcode challenge-response.
	if err := a.verifyRemoteDesktopAuth(ctx, stream, sendMsg); err != nil {
		return
	}

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Step 2: Register session for instant safe teardown on permission revocation.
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

	osLabel := a.sysInfo.OS
	if osLabel == "" {
		osLabel = runtime.GOOS
	}
	infoMsg := fmt.Sprintf("已接入远端 %s 画面通道", osLabel)
	if osLabel == "android" || osLabel == "ios" {
		infoMsg = fmt.Sprintf("已接入移动设备 (%s) 实时画面通道", osLabel)
	}
	clipSupported := clipboardSyncSupported()
	audioDefault := false
	_ = sendMsg(appcatalog.RemoteDesktopMsg{
		Type:          "info",
		OS:            osLabel,
		Message:       infoMsg,
		ClipboardSync: &clipSupported,
		AudioEnabled:  &audioDefault,
	})

	var fps atomic.Int32
	var clipboardSync atomic.Bool
	clipboardSync.Store(clipSupported)
	if osLabel == "android" || osLabel == "ios" {
		fps.Store(5)
	} else {
		fps.Store(2)
	}

	var clipMu sync.Mutex
	lastClipText, _ := ReadOSClipboard()
	if clipSupported {
		go func() {
			ticker := time.NewTicker(800 * time.Millisecond)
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
	}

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
			audioCancel = nil
			audioMu.Unlock()
			if err != nil && aCtx.Err() == nil {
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

	go func() {
		defer cancel()
		for {
			var cmd appcatalog.RemoteDesktopMsg
			if err := appcatalog.ReadLargeJSONFrame(stream, &cmd); err != nil {
				return
			}
			switch cmd.Type {
			case "config":
				if cmd.FPS >= 1 && cmd.FPS <= 12 {
					fps.Store(int32(cmd.FPS))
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
					clipMu.Lock()
					lastClipText = cmd.Text
					clipMu.Unlock()
					_ = WriteOSClipboard(cmd.Text)
				}
			case "refresh":
				select {
				case refreshCh <- struct{}{}:
				default:
				}
			default:
				if handler := a.getExternalInputHandler(); handler != nil {
					handler(cmd)
				}
			}
		}
	}()

	captureAndSend := func() bool {
		var (
			data []byte
			w, h int
			err  error
		)
		if extProvider := a.getExternalScreenProvider(); extProvider != nil {
			data, w, h, err = extProvider()
		} else {
			data, err = captureUnixScreenJPEG()
		}
		if err != nil {
			_ = sendMsg(appcatalog.RemoteDesktopMsg{
				Type:    "error",
				Message: err.Error(),
			})
			select {
			case <-sessCtx.Done():
				return false
			case <-time.After(2500 * time.Millisecond):
				return true
			}
		}
		a.telemetry.rxBytes.Add(int64(len(data)))
		return sendMsg(appcatalog.RemoteDesktopMsg{
			Type:   "frame",
			Width:  w,
			Height: h,
			Format: "jpeg",
			Data:   base64.StdEncoding.EncodeToString(data),
			FPS:    int(fps.Load()),
			Ts:     time.Now().UnixMilli(),
		}) == nil
	}

	if !captureAndSend() {
		return
	}

	for {
		curFPS := int(fps.Load())
		if curFPS < 1 {
			curFPS = 1
		}
		timer := time.NewTimer(time.Second / time.Duration(curFPS))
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
