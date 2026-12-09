package relay

import (
	"sync/atomic"
	"time"
)

const minRateSampleWindow = 50 * time.Millisecond

// RateCalculator computes rolling TX/RX byte-per-second rates using lock-free
// atomic operations so 1,000+ concurrent agents can update counters without contention.
type RateCalculator struct {
	lastNano atomic.Int64
	lastTx   atomic.Int64
	lastRx   atomic.Int64
	txBps    atomic.Int64
	rxBps    atomic.Int64
}

// NewRateCalculator initializes a RateCalculator anchored at now.
func NewRateCalculator(now time.Time) *RateCalculator {
	rc := &RateCalculator{}
	rc.lastNano.Store(now.UnixNano())
	return rc
}

// Sample updates and returns the computed (txBps, rxBps) in bytes per second
// based on cumulative totalTx and totalRx byte counters.
func (r *RateCalculator) Sample(now time.Time, totalTx, totalRx int64) (int64, int64) {
	nowNano := now.UnixNano()
	prevNano := r.lastNano.Load()
	if prevNano == 0 {
		if r.lastNano.CompareAndSwap(0, nowNano) {
			r.lastTx.Store(totalTx)
			r.lastRx.Store(totalRx)
		}
		return 0, 0
	}

	elapsedNano := nowNano - prevNano
	if elapsedNano < int64(minRateSampleWindow) {
		return r.txBps.Load(), r.rxBps.Load()
	}

	if !r.lastNano.CompareAndSwap(prevNano, nowNano) {
		return r.txBps.Load(), r.rxBps.Load()
	}

	prevTx := r.lastTx.Swap(totalTx)
	prevRx := r.lastRx.Swap(totalRx)

	deltaTx := totalTx - prevTx
	deltaRx := totalRx - prevRx
	if deltaTx < 0 {
		deltaTx = 0
	}
	if deltaRx < 0 {
		deltaRx = 0
	}

	elapsedSec := float64(elapsedNano) / float64(time.Second)
	txRate := int64(float64(deltaTx) / elapsedSec)
	rxRate := int64(float64(deltaRx) / elapsedSec)

	r.txBps.Store(txRate)
	r.rxBps.Store(rxRate)
	return txRate, rxRate
}

// Current returns the most recently computed (txBps, rxBps) without advancing the window.
func (r *RateCalculator) Current() (int64, int64) {
	return r.txBps.Load(), r.rxBps.Load()
}
