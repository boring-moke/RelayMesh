package agent

import "github.com/relaymesh/relaymesh/pkg/appcatalog"

// ExternalScreenProvider supplies live JPEG frames from a platform-native capture source
// (for example, Android MediaProjection or iOS ReplayKit Broadcast).
type ExternalScreenProvider func() (jpegBytes []byte, width int, height int, err error)

// ExternalInputHandler receives remote mouse/keyboard/touch events from Master Console
// on platforms where input injection is handled by a native host bridge (e.g. Android Accessibility).
type ExternalInputHandler func(msg appcatalog.RemoteDesktopMsg)

// SetExternalScreenProvider registers or clears a custom live screen frame provider on this Agent.
func (a *Agent) SetExternalScreenProvider(fn ExternalScreenProvider) {
	a.extMediaMu.Lock()
	a.extScreenProvider = fn
	a.extMediaMu.Unlock()
}

// SetExternalInputHandler registers or clears a custom remote input handler on this Agent.
func (a *Agent) SetExternalInputHandler(fn ExternalInputHandler) {
	a.extMediaMu.Lock()
	a.extInputHandler = fn
	a.extMediaMu.Unlock()
}

func (a *Agent) getExternalScreenProvider() ExternalScreenProvider {
	a.extMediaMu.RLock()
	fn := a.extScreenProvider
	a.extMediaMu.RUnlock()
	return fn
}

func (a *Agent) getExternalInputHandler() ExternalInputHandler {
	a.extMediaMu.RLock()
	fn := a.extInputHandler
	a.extMediaMu.RUnlock()
	return fn
}
