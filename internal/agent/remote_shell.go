package agent

import (
	"context"
	"io"
	"os"
	"runtime"
	"sync"

	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

// serveRemoteShell implements the separate built-in Remote Command Shell application
// (builtin-remote-shell, port=0), gated independently by the Node's AppPolicies and passcode auth.
func (a *Agent) serveRemoteShell(ctx context.Context, stream *yamux.Stream) {
	var writeMu sync.Mutex
	sendMsg := func(m appcatalog.RemoteShellMsg) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return appcatalog.WriteLargeJSONFrame(stream, &m)
	}

	// Step 1: Mandatory end-to-end Device Code + Rotating Passcode challenge-response.
	if err := a.verifyRemoteShellAuth(ctx, stream, sendMsg); err != nil {
		return
	}

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Step 2: Register active remote session so revoking permission cuts shell immediately & safely.
	_, unregister := a.sessions.Register(
		appcatalog.AppBuiltinRemoteCmd,
		true,
		cancel,
		stream,
		func(reason string) {
			_ = sendMsg(appcatalog.RemoteShellMsg{
				Type:    "revoked",
				Reason:  reason,
				Message: reason,
			})
		},
	)
	defer unregister()
	defer func() {
		if a.creds.ShouldRotateAfterSession() {
			a.RotateRemotePasscode("远程命令行会话结束自动刷新")
		}
	}()

	a.telemetry.addLog("info", "已建立加密远程命令行控制会话 (builtin-remote-shell)")
	defer a.telemetry.addLog("info", "内置远程命令行控制会话已结束")

	cmd, shellName := buildShellCommand()
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		_ = sendMsg(appcatalog.RemoteShellMsg{Type: "error", Message: err.Error()})
		return
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = sendMsg(appcatalog.RemoteShellMsg{Type: "error", Message: err.Error()})
		return
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = sendMsg(appcatalog.RemoteShellMsg{Type: "error", Message: err.Error()})
		return
	}
	if err := cmd.Start(); err != nil {
		_ = sendMsg(appcatalog.RemoteShellMsg{Type: "error", Message: "启动远端命令行失败: " + err.Error()})
		return
	}

	go func() {
		<-sessCtx.Done()
		_ = stdinPipe.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	cwd, _ := os.Getwd()
	host, _ := os.Hostname()
	_ = sendMsg(appcatalog.RemoteShellMsg{
		Type:     "ready",
		Shell:    shellName,
		OS:       runtime.GOOS,
		Hostname: host,
		Cwd:      cwd,
	})

	var ioWg sync.WaitGroup
	pipeReader := func(r io.Reader, kind string) {
		defer ioWg.Done()
		buf := make([]byte, 8192)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				a.telemetry.rxBytes.Add(int64(n))
				if sendErr := sendMsg(appcatalog.RemoteShellMsg{
					Type:   "output",
					Stream: kind,
					Data:   string(buf[:n]),
				}); sendErr != nil {
					cancel()
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	ioWg.Add(2)
	go pipeReader(stdoutPipe, "stdout")
	go pipeReader(stderrPipe, "stderr")

	// Read commands/input from Master Console.
	go func() {
		defer cancel()
		for {
			var msg appcatalog.RemoteShellMsg
			if err := appcatalog.ReadLargeJSONFrame(stream, &msg); err != nil {
				return
			}
			if msg.Type == "input" && msg.Data != "" {
				a.telemetry.txBytes.Add(int64(len(msg.Data)))
				if _, err := io.WriteString(stdinPipe, msg.Data); err != nil {
					return
				}
			}
		}
	}()

	waitErr := cmd.Wait()
	ioWg.Wait()
	code := 0
	if waitErr != nil && cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	_ = sendMsg(appcatalog.RemoteShellMsg{Type: "exit", Code: code})
}
