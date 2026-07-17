// Package warden — MACS §12 Recovery & Operations
//
// Warden handles crash recovery, policy-driven operations, and human
// escalation. It monitors agent heartbeats, detects crashes, executes
// recovery plans, and enforces declarative policies.
//
// IBM lineage: ARM (Automatic Restart Manager) + System Automation
package warden

import (
	"fmt"
	"sync"
	"time"
)

// EscalationLevel defines the severity tier for automated responses.
type EscalationLevel int

const (
	EscL0Informational  EscalationLevel = iota // log only
	EscL1Warning                               // notify owner
	EscL2ActionRequired                        // auto-mitigate
	EscL3Critical                              // mitigate + escalate to human
)

func (el EscalationLevel) String() string {
	switch el {
	case EscL0Informational:
		return "L0-informational"
	case EscL1Warning:
		return "L1-warning"
	case EscL2ActionRequired:
		return "L2-action-required"
	case EscL3Critical:
		return "L3-critical"
	default:
		return fmt.Sprintf("unknown-escalation(%d)", el)
	}
}

// ── Crash Detection ──

// CrashDetector monitors agent heartbeats and detects crashes.
type CrashDetector struct {
	mu         sync.RWMutex
	heartbeats map[string]time.Time       // agent name → last heartbeat
	failures   map[string][]time.Time     // agent name → recent failure times
	window     time.Duration               // crash-loop detection window
}

// NewCrashDetector creates a crash detector with a crash-loop window.
func NewCrashDetector(loopWindow time.Duration) *CrashDetector {
	return &CrashDetector{
		heartbeats: make(map[string]time.Time),
		failures:   make(map[string][]time.Time),
		window:     loopWindow,
	}
}

// MarkHeartbeat records a heartbeat for an agent.
func (cd *CrashDetector) MarkHeartbeat(agent string) {
	cd.mu.Lock()
	defer cd.mu.Unlock()
	cd.heartbeats[agent] = time.Now()
}

// Check returns true if an agent has crashed (no heartbeat within timeout).
func (cd *CrashDetector) Check(agent string, timeout time.Duration) bool {
	cd.mu.RLock()
	defer cd.mu.RUnlock()

	lastBeat, ok := cd.heartbeats[agent]
	if !ok {
		// Never seen — treat as potential crash
		return true
	}
	return time.Since(lastBeat) > timeout
}

// RecordFailure records a crash event for crash-loop detection.
// Returns true if the agent has entered a crash loop (3+ failures in window).
func (cd *CrashDetector) RecordFailure(agent string) bool {
	cd.mu.Lock()
	defer cd.mu.Unlock()

	now := time.Now()
	cd.failures[agent] = append(cd.failures[agent], now)

	// Prune old failures outside the window
	cutoff := now.Add(-cd.window)
	recent := make([]time.Time, 0)
	for _, t := range cd.failures[agent] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	cd.failures[agent] = recent

	return len(recent) >= 3
}

// ActiveFailures returns the count of recent failures for an agent.
func (cd *CrashDetector) ActiveFailures(agent string) int {
	cd.mu.RLock()
	defer cd.mu.RUnlock()
	return len(cd.failures[agent])
}
