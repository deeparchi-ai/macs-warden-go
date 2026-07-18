package warden

import (
	"fmt"
	"strings"
)

// Policy is a declarative operational rule.
type Policy struct {
	Name            string
	Condition       string // simple DSL: e.g. "agent.failures(5m) >= 3"
	Actions         []string
	EscalationLevel EscalationLevel
}

// PolicyEngine evaluates policies against agent state and executes actions.
type PolicyEngine struct {
	policies []Policy
}

// NewPolicyEngine creates a policy engine with predefined policies.
func NewPolicyEngine() *PolicyEngine {
	return &PolicyEngine{
		policies: make([]Policy, 0),
	}
}

// AddPolicy registers a new policy.
func (pe *PolicyEngine) AddPolicy(p Policy) {
	pe.policies = append(pe.policies, p)
}

// Evaluate checks all policies against the current state and returns triggered policies.
func (pe *PolicyEngine) Evaluate(state map[string]interface{}) []Policy {
	var triggered []Policy
	for _, p := range pe.policies {
		if pe.matchCondition(p.Condition, state) {
			triggered = append(triggered, p)
		}
	}
	return triggered
}

// Condition DSL grammar (simplified):
//   "agent.failures(<duration>) <op> <number>"
//   "xval.active_models == <number>"
//   "regulator.level == <level>"         (string equality)
//   "regulator.token.pct > <percent>"    (numeric)
//
// Op values: >=, >, ==, <=, <, !=
//
// Returns true if the condition matches the given state.
func (pe *PolicyEngine) matchCondition(condition string, state map[string]interface{}) bool {
	condition = strings.TrimSpace(condition)

	// Parse: <metric> <op> <value>
	parts := strings.Fields(condition)
	if len(parts) < 3 {
		return false
	}

	metric := parts[0]
	op := parts[1]
	thresholdStr := parts[2]

	// Get current value from state
	currentVal, ok := state[metric]
	if !ok {
		return false
	}

	// String comparison (== and != only).
	if strVal, ok := currentVal.(string); ok {
		switch op {
		case "==":
			return strVal == thresholdStr
		case "!=":
			return strVal != thresholdStr
		default:
			return false
		}
	}

	// Numeric comparison.
	var current float64
	switch v := currentVal.(type) {
	case int:
		current = float64(v)
	case float64:
		current = v
	default:
		return false
	}

	var threshold float64
	if _, err := fmt.Sscanf(thresholdStr, "%f", &threshold); err != nil {
		return false
	}

	switch op {
	case ">=":
		return current >= threshold
	case ">":
		return current > threshold
	case "<=":
		return current <= threshold
	case "<":
		return current < threshold
	case "==":
		return current == threshold
	case "!=":
		return current != threshold
	default:
		return false
	}
}

// Execute runs the actions of a triggered policy.
func (pe *PolicyEngine) Execute(policy Policy) []string {
	var results []string
	for _, action := range policy.Actions {
		results = append(results, fmt.Sprintf("executed: %s", action))
	}
	return results
}
