package extensions

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultEventHistorySize is the default ring buffer capacity retained in memory.
const DefaultEventHistorySize = 200

type eventSubscriber struct {
	ch chan ExtensionEvent
}

// EventBus is a thread-safe publish/subscribe hub with a bounded ring buffer of recent
// ExtensionEvents feeding WebSocket clients, Wails UI hooks, and outbound webhooks.
type EventBus struct {
	mu        sync.RWMutex
	capacity  int
	ring      []ExtensionEvent
	head      int // next write position
	count     int // number of valid items in ring
	subs      map[string]*eventSubscriber
	callbacks map[string]func(ExtensionEvent)
	closed    bool
	seq       atomic.Uint64
}

// NewEventBus creates a new EventBus retaining up to historySize recent events (defaults to 200).
func NewEventBus(historySize int) *EventBus {
	if historySize <= 0 {
		historySize = DefaultEventHistorySize
	}
	return &EventBus{
		capacity:  historySize,
		ring:      make([]ExtensionEvent, historySize),
		subs:      make(map[string]*eventSubscriber),
		callbacks: make(map[string]func(ExtensionEvent)),
	}
}

// Publish constructs and broadcasts a new ExtensionEvent.
func (b *EventBus) Publish(eventType, nodeID, source string, data map[string]any) ExtensionEvent {
	return b.PublishEvent(ExtensionEvent{
		Type:   eventType,
		NodeID: nodeID,
		Source: source,
		Data:   data,
	})
}

// PublishEvent records evt in the ring buffer and delivers it non-blockingly to all subscribers.
func (b *EventBus) PublishEvent(evt ExtensionEvent) ExtensionEvent {
	if evt.Timestamp == 0 {
		evt.Timestamp = time.Now().UnixMilli()
	}
	if strings.TrimSpace(evt.ID) == "" {
		seq := b.seq.Add(1)
		evt.ID = fmt.Sprintf("evt-%d-%d", evt.Timestamp, seq)
	}
	if evt.Data != nil {
		copied := make(map[string]any, len(evt.Data))
		for k, v := range evt.Data {
			copied[k] = v
		}
		evt.Data = copied
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return evt
	}

	// Store in ring buffer.
	b.ring[b.head] = evt
	b.head = (b.head + 1) % b.capacity
	if b.count < b.capacity {
		b.count++
	}

	// Non-blocking delivery to channel subscribers.
	for _, sub := range b.subs {
		select {
		case sub.ch <- evt:
		default:
			// Slow consumer: drop oldest buffered event if possible and push latest.
			select {
			case <-sub.ch:
			default:
			}
			select {
			case sub.ch <- evt:
			default:
			}
		}
	}

	// Snapshot callbacks to invoke outside the mutex.
	cbs := make([]func(ExtensionEvent), 0, len(b.callbacks))
	for _, fn := range b.callbacks {
		cbs = append(cbs, fn)
	}
	b.mu.Unlock()

	for _, fn := range cbs {
		fn(evt)
	}
	return evt
}

// Recent returns up to limit recent events (in chronological oldest->newest order).
// If eventType is non-empty, only events matching eventType are returned.
func (b *EventBus) Recent(limit int, eventType string) []ExtensionEvent {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.count == 0 {
		return []ExtensionEvent{}
	}

	if limit <= 0 || limit > b.capacity {
		limit = b.capacity
	}

	start := (b.head - b.count + b.capacity) % b.capacity
	filter := strings.TrimSpace(eventType)

	matched := make([]ExtensionEvent, 0, b.count)
	for i := 0; i < b.count; i++ {
		idx := (start + i) % b.capacity
		evt := b.ring[idx]
		if filter != "" && evt.Type != filter {
			continue
		}
		matched = append(matched, cloneEvent(evt))
	}

	if len(matched) > limit {
		matched = matched[len(matched)-limit:]
	}
	return matched
}

// Subscribe creates a buffered channel receiving future published events.
// Call the returned unsubscribe function when done to avoid leaks.
func (b *EventBus) Subscribe(bufferSize int) (string, <-chan ExtensionEvent, func()) {
	if bufferSize <= 0 {
		bufferSize = 64
	}
	subID := fmt.Sprintf("sub-%d", b.seq.Add(1))
	ch := make(chan ExtensionEvent, bufferSize)

	b.mu.Lock()
	if b.closed {
		close(ch)
		b.mu.Unlock()
		return subID, ch, func() {}
	}
	b.subs[subID] = &eventSubscriber{ch: ch}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if sub, ok := b.subs[subID]; ok {
				delete(b.subs, subID)
				close(sub.ch)
			}
			b.mu.Unlock()
		})
	}
	return subID, ch, unsubscribe
}

// OnEvent registers an inline callback invoked on every published event (e.g. for Wails UI or webhooks).
// Callbacks must be fast and non-blocking; offload network I/O to async workers.
func (b *EventBus) OnEvent(fn func(ExtensionEvent)) func() {
	if fn == nil {
		return func() {}
	}
	cbID := fmt.Sprintf("cb-%d", b.seq.Add(1))

	b.mu.Lock()
	if !b.closed {
		b.callbacks[cbID] = fn
	}
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.callbacks, cbID)
			b.mu.Unlock()
		})
	}
}

// Close shuts down the EventBus and closes all active subscriber channels.
func (b *EventBus) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	for id, sub := range b.subs {
		close(sub.ch)
		delete(b.subs, id)
	}
	b.callbacks = make(map[string]func(ExtensionEvent))
	b.mu.Unlock()
}

func cloneEvent(evt ExtensionEvent) ExtensionEvent {
	cp := evt
	if evt.Data != nil {
		cp.Data = make(map[string]any, len(evt.Data))
		for k, v := range evt.Data {
			cp.Data[k] = v
		}
	}
	return cp
}
