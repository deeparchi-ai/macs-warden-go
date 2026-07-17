# MACS §12 Warden — Recovery & Operations

> **IBM lineage:** ARM (Automatic Restart Manager) + System Automation

Warden handles crash recovery, policy-driven operations, and human escalation for the MACS agent fleet.

## Crash Recovery

| Condition | Action |
|-----------|--------|
| Agent crash detected | DUMP snapshot → restart → restore from Curator → replay from Loom fork point |
| 3 crashes in 5 min | Suspend agent → notify human |
| Kernel unresponsive > 5s | Watchdog restart |
| Model vendor outage cascade | Global pause → notify human |

## Policy Engine

Declarative rules for automated operations:

```yaml
policies:
  - name: agent-crash-loop
    condition: agent.failures(5m) >= 3
    action: [suspend_agent, notify_human, escalate_after(30m)]
  - name: vendor-total-outage
    condition: xval.active_models == 0
    action: [global_pause, notify_human, await_manual_restore]
```

## Escalation Levels

| Level | Trigger | Action |
|:-----:|---------|--------|
| L0 | Informational | Log to Chronicle |
| L1 | Warning | Notify agent owner |
| L2 | Action required | Auto-mitigate |
| L3 | Critical | Mitigate + escalate to human |

## Implementation

- `pkg/warden/` — Go package, 12+ tests
- Heartbeat-based crash detection
- Declarative policy engine with condition matching
- Four-tier escalation with configurable chains

See [MACS Governance Spec v3.0](https://github.com/deeparchi-ai/MAEA-Framework/blob/main/specs/macs-governance-spec.md#12-warden--recovery--operations) for full design.
