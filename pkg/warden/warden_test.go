package warden

import (
	"sync"
	"testing"
	"time"
)

func TestEscalationLevel_String(t *testing.T) {
	tests := []struct {
		el   EscalationLevel
		want string
	}{
		{EscL0Informational, "L0-informational"},
		{EscL1Warning, "L1-warning"},
		{EscL2ActionRequired, "L2-action-required"},
		{EscL3Critical, "L3-critical"},
	}
	for _, tt := range tests {
		if got := tt.el.String(); got != tt.want {
			t.Errorf("EscalationLevel(%d).String() = %q, want %q", tt.el, got, tt.want)
		}
	}
}

func TestCrashDetector_MarkAndCheck(t *testing.T) {
	cd := NewCrashDetector(5 * time.Minute)
	cd.MarkHeartbeat("agent-a")

	if cd.Check("agent-a", 1*time.Second) {
		t.Error("agent-a just heartbeated, should be alive")
	}

	if !cd.Check("ghost", 1*time.Second) {
		t.Error("ghost never heartbeated, should be detected as crashed")
	}
}

func TestCrashDetector_Timeout(t *testing.T) {
	cd := NewCrashDetector(5 * time.Minute)
	cd.MarkHeartbeat("agent-b")

	// Force old heartbeat
	cd.mu.Lock()
	cd.heartbeats["agent-b"] = time.Now().Add(-1 * time.Minute)
	cd.mu.Unlock()

	if !cd.Check("agent-b", 30*time.Second) {
		t.Error("agent-b should be detected as crashed after timeout")
	}
}

func TestCrashDetector_CrashLoop(t *testing.T) {
	cd := NewCrashDetector(10 * time.Minute)
	// Simulate 3 failures
	if cd.RecordFailure("agent-x") {
		t.Error("first failure should not trigger loop")
	}
	if cd.RecordFailure("agent-x") {
		t.Error("second failure should not trigger loop")
	}
	if !cd.RecordFailure("agent-x") {
		t.Error("third failure should trigger crash loop")
	}
	if cd.ActiveFailures("agent-x") != 3 {
		t.Errorf("expected 3 active failures, got %d", cd.ActiveFailures("agent-x"))
	}
}

func TestCrashDetector_FailuresExpire(t *testing.T) {
	cd := NewCrashDetector(1 * time.Millisecond)
	cd.RecordFailure("agent-e")
	cd.RecordFailure("agent-e")

	time.Sleep(10 * time.Millisecond) // window expired

	if cd.RecordFailure("agent-e") {
		t.Error("old failures should have expired, loop should not trigger on one new failure")
	}
}

func TestCrashDetector_Concurrent(t *testing.T) {
	cd := NewCrashDetector(1 * time.Minute)
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cd.MarkHeartbeat("concurrent-agent")
			cd.RecordFailure("concurrent-agent")
		}(i)
	}
	wg.Wait()

	// Should not panic
	if cd.Check("concurrent-agent", 1*time.Second) {
		t.Error("agent should be alive after heartbeats")
	}
}

func TestPolicyEngine_Match(t *testing.T) {
	pe := NewPolicyEngine()
	pe.AddPolicy(Policy{
		Name:            "crash-loop",
		Condition:       "agent.failures >= 3",
		Actions:         []string{"suspend", "notify"},
		EscalationLevel: EscL2ActionRequired,
	})
	pe.AddPolicy(Policy{
		Name:            "vendor-outage",
		Condition:       "xval.active_models == 0",
		Actions:         []string{"global_pause", "notify_human"},
		EscalationLevel: EscL3Critical,
	})

	state := map[string]interface{}{
		"agent.failures":    3,
		"xval.active_models": 1,
	}
	triggered := pe.Evaluate(state)
	if len(triggered) != 1 {
		t.Errorf("expected 1 triggered policy, got %d", len(triggered))
	}
	if triggered[0].Name != "crash-loop" {
		t.Errorf("expected crash-loop, got %s", triggered[0].Name)
	}
}

func TestPolicyEngine_MultipleTriggers(t *testing.T) {
	pe := NewPolicyEngine()
	pe.AddPolicy(Policy{Name: "p1", Condition: "errors > 10", Actions: []string{"alert"}, EscalationLevel: EscL1Warning})
	pe.AddPolicy(Policy{Name: "p2", Condition: "latency > 5.0", Actions: []string{"degrade"}, EscalationLevel: EscL2ActionRequired})

	state := map[string]interface{}{
		"errors":  20,
		"latency": 7.5,
	}
	triggered := pe.Evaluate(state)
	if len(triggered) != 2 {
		t.Errorf("expected 2 triggered, got %d", len(triggered))
	}
}

func TestPolicyEngine_NoMatch(t *testing.T) {
	pe := NewPolicyEngine()
	pe.AddPolicy(Policy{Name: "p1", Condition: "errors > 10", Actions: []string{"alert"}, EscalationLevel: EscL1Warning})

	state := map[string]interface{}{"errors": 5}
	triggered := pe.Evaluate(state)
	if len(triggered) != 0 {
		t.Errorf("expected 0 triggered, got %d", len(triggered))
	}
}

func TestPolicyEngine_MissingMetric(t *testing.T) {
	pe := NewPolicyEngine()
	pe.AddPolicy(Policy{Name: "p1", Condition: "missing > 10", Actions: []string{"alert"}, EscalationLevel: EscL1Warning})

	state := map[string]interface{}{"other": 100}
	triggered := pe.Evaluate(state)
	if len(triggered) != 0 {
		t.Errorf("expected 0 triggered for missing metric, got %d", len(triggered))
	}
}

func TestEscalationChain(t *testing.T) {
	levels := []EscalationLevel{EscL0Informational, EscL1Warning, EscL2ActionRequired, EscL3Critical}
	chain := NewEscalationChain(levels, "test incident")

	if chain.Current() != EscL0Informational {
		t.Errorf("initial current = %s, want L0", chain.Current())
	}

	// Escalate through all levels
	expected := []EscalationLevel{EscL0Informational, EscL1Warning, EscL2ActionRequired, EscL3Critical}
	for i, want := range expected {
		got := chain.Escalate()
		if got != want {
			t.Errorf("escalation %d: got %s, want %s", i, got, want)
		}
	}

	if !chain.IsAtMax() {
		t.Error("should be at max after 4 escalations")
	}

	// Further escalation stays at max
	next := chain.Escalate()
	if next != EscL3Critical {
		t.Errorf("beyond max should stay at L3, got %s", next)
	}
}

func TestPolicyEngine_Execute(t *testing.T) {
	pe := NewPolicyEngine()
	p := Policy{Name: "test", Actions: []string{"log", "notify", "restart"}}
	results := pe.Execute(p)
	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
	if results[0] != "executed: log" {
		t.Errorf("expected 'executed: log', got %q", results[0])
	}
}

func TestPolicyEngine_StringCondition(t *testing.T) {
	pe := NewPolicyEngine()
	pe.AddPolicy(Policy{Name: "yellow", Condition: "regulator.level == YELLOW", Actions: []string{"notify_owner"}})
	pe.AddPolicy(Policy{Name: "red", Condition: "regulator.level == RED", Actions: []string{"suspend_l2_l3"}})
	pe.AddPolicy(Policy{Name: "black", Condition: "regulator.level == BLACK", Actions: []string{"allow_l1_only"}})

	tests := []struct {
		level    string
		expected string
	}{
		{"GREEN", ""},
		{"YELLOW", "yellow"},
		{"RED", "red"},
		{"BLACK", "black"},
	}

	for _, tc := range tests {
		triggered := pe.Evaluate(map[string]interface{}{"regulator.level": tc.level})
		if tc.expected == "" {
			if len(triggered) != 0 {
				t.Errorf("level=%s: expected no trigger, got %d", tc.level, len(triggered))
			}
		} else {
			if len(triggered) != 1 {
				t.Errorf("level=%s: expected 1 trigger, got %d", tc.level, len(triggered))
			} else if triggered[0].Name != tc.expected {
				t.Errorf("level=%s: got %s, want %s", tc.level, triggered[0].Name, tc.expected)
			}
		}
	}
}
