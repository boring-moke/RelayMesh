//go:build !windows

package agent

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"runtime"
)

const targetAudioSampleRate = 24000

func audioSyncSupported() bool {
	if runtime.GOOS == "linux" {
		if _, err := exec.LookPath("parec"); err == nil {
			return true
		}
		if _, err := exec.LookPath("pw-record"); err == nil {
			return true
		}
	}
	return false
}

// streamSystemAudioPCM captures monitor audio on Linux (PulseAudio/PipeWire) when available.
func streamSystemAudioPCM(ctx context.Context, onChunk func(pcm []byte, sampleRate, channels int) error) error {
	if runtime.GOOS != "linux" {
		return errors.New("当前平台暂不支持系统音频环回捕获（Windows 节点原生免配置支持）")
	}
	var cmd *exec.Cmd
	if p, err := exec.LookPath("parec"); err == nil {
		cmd = exec.CommandContext(ctx, p, "--format=s16le", "--rate=24000", "--channels=1", "--latency-msec=40")
	} else if p, err := exec.LookPath("pw-record"); err == nil {
		cmd = exec.CommandContext(ctx, p, "--format=s16", "--rate=24000", "--channels=1", "-")
	} else {
		return errors.New("Linux 节点缺少 PulseAudio (parec) 或 PipeWire (pw-record)")
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	buf := make([]byte, 2160) // ~45ms @ 24kHz mono s16le
	for {
		n, err := io.ReadFull(stdout, buf)
		if n > 0 {
			if cbErr := onChunk(buf[:n], targetAudioSampleRate, 1); cbErr != nil {
				return cbErr
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}
