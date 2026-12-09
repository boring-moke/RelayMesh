//go:build windows

package agent

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Pure-Go Windows Core Audio WASAPI Loopback Capture (zero CGo, zero external DLLs).
// Captures real-time system output audio and resamples to compact 24kHz Mono 16-bit LE PCM.

const (
	coinitMultiThreaded         = 0x0
	clsctxAll                   = 0x17
	eRender                     = 0
	eConsole                    = 0
	audclntSharemodeShared      = 0
	audclntStreamflagsLoopback  = 0x00020000
	audclntBufferflagsSilent    = 0x2
	waveFormatPCM               = 1
	waveFormatIEEEFloat         = 3
	waveFormatExtensible        = 0xFFFE
	targetAudioSampleRate       = 24000
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	ole32DLL           = syscall.NewLazyDLL("ole32.dll")
	procCoInitEx       = ole32DLL.NewProc("CoInitializeEx")
	procCoUninit       = ole32DLL.NewProc("CoUninitialize")
	procCoCreateInst   = ole32DLL.NewProc("CoCreateInstance")
	procCoTaskMemFree  = ole32DLL.NewProc("CoTaskMemFree")

	clsidMMDeviceEnumerator = comGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = comGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = comGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = comGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	ksdataformatSubIEEEFlt  = comGUID{0x00000003, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	CbSize         uint16
}

type waveFormatExtensibleStruct struct {
	Format              waveFormatEx
	ValidBitsPerSample  uint16
	ChannelMask         uint32
	SubFormat           comGUID
}

func rawPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func comCall(obj unsafe.Pointer, methodIdx uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, methodIdx*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 0, len(args)+1)
	callArgs = append(callArgs, uintptr(obj))
	callArgs = append(callArgs, args...)
	r1, _, _ := syscall.SyscallN(fn, callArgs...)
	return r1
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2) // IUnknown::Release
	}
}

func audioSyncSupported() bool { return true }

// streamSystemAudioPCM captures Windows loopback system audio and invokes onChunk with 24kHz mono s16le PCM.
func streamSystemAudioPCM(ctx context.Context, onChunk func(pcm []byte, sampleRate, channels int) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitEx.Call(0, coinitMultiThreaded)
	// S_OK (0) or S_FALSE (1) means we must call CoUninitialize; RPC_E_CHANGED_MODE (0x80010106) means already init.
	if hr == 0 || hr == 1 {
		defer procCoUninit.Call()
	}

	var enumerator unsafe.Pointer
	hr, _, _ = procCoCreateInst.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if int32(hr) < 0 || enumerator == nil {
		return fmt.Errorf("WASAPI 初始化失败 (0x%x)", uint32(hr))
	}
	defer comRelease(enumerator)

	// IMMDeviceEnumerator::GetDefaultAudioEndpoint (vtable index 4)
	var device unsafe.Pointer
	hr = comCall(enumerator, 4, eRender, eConsole, uintptr(unsafe.Pointer(&device)))
	if int32(hr) < 0 || device == nil {
		return fmt.Errorf("未找到系统音频输出设备 (0x%x)", uint32(hr))
	}
	defer comRelease(device)

	// IMMDevice::Activate (vtable index 3)
	var audioClient unsafe.Pointer
	hr = comCall(device, 3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&audioClient)))
	if int32(hr) < 0 || audioClient == nil {
		return fmt.Errorf("激活系统音频客户端失败 (0x%x)", uint32(hr))
	}
	defer comRelease(audioClient)

	// IAudioClient::GetMixFormat (vtable index 8)
	var pwfx unsafe.Pointer
	hr = comCall(audioClient, 8, uintptr(unsafe.Pointer(&pwfx)))
	if int32(hr) < 0 || pwfx == nil {
		return fmt.Errorf("读取音频混音格式失败 (0x%x)", uint32(hr))
	}
	defer procCoTaskMemFree.Call(uintptr(pwfx))

	wf := *(*waveFormatEx)(pwfx)
	isFloat := wf.FormatTag == waveFormatIEEEFloat
	if wf.FormatTag == waveFormatExtensible && wf.CbSize >= 22 {
		ext := *(*waveFormatExtensibleStruct)(pwfx)
		isFloat = ext.SubFormat == ksdataformatSubIEEEFlt
	}
	srcRate := int(wf.SamplesPerSec)
	srcCh := int(wf.Channels)
	if srcRate <= 0 || srcCh <= 0 {
		return fmt.Errorf("无效的系统音频参数 (%dHz/%dch)", srcRate, srcCh)
	}

	// IAudioClient::Initialize (vtable index 3): 100ms buffer (1,000,000 * 100ns units)
	bufferDuration := uintptr(1_000_000)
	hr = comCall(
		audioClient,
		3,
		audclntSharemodeShared,
		audclntStreamflagsLoopback,
		bufferDuration,
		0,
		uintptr(pwfx),
		0,
	)
	if int32(hr) < 0 {
		return fmt.Errorf("WASAPI Loopback 启动失败 (0x%x)", uint32(hr))
	}

	// IAudioClient::GetService (vtable index 14) -> IAudioCaptureClient
	var captureClient unsafe.Pointer
	hr = comCall(audioClient, 14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&captureClient)))
	if int32(hr) < 0 || captureClient == nil {
		return fmt.Errorf("获取音频捕获句柄失败 (0x%x)", uint32(hr))
	}
	defer comRelease(captureClient)

	// IAudioClient::Start (vtable index 10)
	hr = comCall(audioClient, 10)
	if int32(hr) < 0 {
		return fmt.Errorf("开始音频流失败 (0x%x)", uint32(hr))
	}
	defer comCall(audioClient, 11) // IAudioClient::Stop

	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()

	outPCM := make([]byte, 0, targetAudioSampleRate*2/10)
	var resampleAcc float64
	step := float64(srcRate) / float64(targetAudioSampleRate)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		for {
			// IAudioCaptureClient::GetNextPacketSize (vtable index 5)
			var packetFrames uint32
			hr = comCall(captureClient, 5, uintptr(unsafe.Pointer(&packetFrames)))
			if int32(hr) < 0 || packetFrames == 0 {
				break
			}

			// IAudioCaptureClient::GetBuffer (vtable index 3)
			var dataPtr unsafe.Pointer
			var numFrames uint32
			var flags uint32
			hr = comCall(
				captureClient,
				3,
				uintptr(unsafe.Pointer(&dataPtr)),
				uintptr(unsafe.Pointer(&numFrames)),
				uintptr(unsafe.Pointer(&flags)),
				0,
				0,
			)
			if int32(hr) < 0 {
				break
			}

			if numFrames > 0 {
				silent := (flags & audclntBufferflagsSilent) != 0
				if !silent && dataPtr != nil {
					for resampleAcc < float64(numFrames) {
						idx := int(resampleAcc)
						sample := extractMonoSample(dataPtr, idx, srcCh, wf.BitsPerSample, isFloat)
						if sample > 1.0 {
							sample = 1.0
						} else if sample < -1.0 {
							sample = -1.0
						}
						s16 := int16(sample * 32767.0)
						outPCM = binary.LittleEndian.AppendUint16(outPCM, uint16(s16))
						resampleAcc += step
					}
					resampleAcc -= float64(numFrames)
				} else {
					// Keep silence frames lightweight: only advance resampler without spamming zero packets.
					resampleAcc = 0
				}
			}

			// IAudioCaptureClient::ReleaseBuffer (vtable index 4)
			comCall(captureClient, 4, uintptr(numFrames))

			// Emit ~45ms packets (1080 samples = 2160 bytes) for crisp low-latency playback.
			if len(outPCM) >= 2160 {
				if err := onChunk(outPCM, targetAudioSampleRate, 1); err != nil {
					return err
				}
				outPCM = outPCM[:0]
			}
		}
	}
}

func extractMonoSample(dataPtr unsafe.Pointer, frameIdx, channels int, bitsPerSample uint16, isFloat bool) float64 {
	var sum float64
	if isFloat && bitsPerSample == 32 {
		floats := unsafe.Slice((*float32)(dataPtr), (frameIdx+1)*channels)
		base := frameIdx * channels
		for c := 0; c < channels; c++ {
			v := float64(floats[base+c])
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				sum += v
			}
		}
		return sum / float64(channels)
	}
	if bitsPerSample == 16 {
		ints := unsafe.Slice((*int16)(dataPtr), (frameIdx+1)*channels)
		base := frameIdx * channels
		for c := 0; c < channels; c++ {
			sum += float64(ints[base+c]) / 32768.0
		}
		return sum / float64(channels)
	}
	return 0
}
