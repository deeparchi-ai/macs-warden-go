package warden

// EscalationChain defines a sequence of escalation actions at
// increasing severity levels. Each level triggers when the lower
// level hasn't resolved the incident within its timeout.
type EscalationChain struct {
	Levels []EscalationLevel
	Reason string
	CurrentLevel int // -1 = not started
}

// NewEscalationChain creates a chain with the given escalation levels.
func NewEscalationChain(levels []EscalationLevel, reason string) *EscalationChain {
	return &EscalationChain{
		Levels:       levels,
		Reason:       reason,
		CurrentLevel: -1,
	}
}

// Escalate moves to the next severity level. Returns the new level.
func (ec *EscalationChain) Escalate() EscalationLevel {
	if ec.CurrentLevel < len(ec.Levels)-1 {
		ec.CurrentLevel++
	}
	return ec.Levels[ec.CurrentLevel]
}

// Current returns the current escalation level, or -1 if not started.
func (ec *EscalationChain) Current() EscalationLevel {
	if ec.CurrentLevel < 0 {
		// return highest level as "before first escalation" indicator
		return EscL0Informational
	}
	return ec.Levels[ec.CurrentLevel]
}

// IsAtMax returns true if the chain has reached its highest level.
func (ec *EscalationChain) IsAtMax() bool {
	return ec.CurrentLevel >= len(ec.Levels)-1
}
