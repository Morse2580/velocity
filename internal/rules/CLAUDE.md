# claude.md - Rules Engine (`/internal/rules`)

## Component Purpose
Fast, explainable decision logic using compiled YAML predicates. First line of defense with **≤0.5ms p99 target**.

## Architecture
```go
type RulesEngine interface {
    Evaluate(ctx context.Context, req *AuthRequest, state *AccountState) (*RuleResult, error)
    ReloadRules(rulebookPath string) error
    GetActiveRules() []RuleInfo
}

type Rule struct {
    ID          string                 `yaml:"id"`
    Name        string                 `yaml:"name"`  
    Priority    int                    `yaml:"priority"`
    Conditions  []Condition            `yaml:"conditions"`
    Action      Action                 `yaml:"action"`
    ReasonCode  string                 `yaml:"reason_code"`
    Enabled     bool                   `yaml:"enabled"`
}
```

## Rule Categories
1. **Velocity Rules:** Transaction frequency, amounts over time windows
2. **Limit Rules:** Single transaction, daily/monthly limits
3. **Geographic Rules:** Country blocks, impossible travel detection
4. **Merchant Rules:** MCC restrictions, merchant risk scores
5. **Device/Channel Rules:** First-time device, unusual channels

## YAML Rule Format
```yaml
rules:
  - id: "R001_VELOCITY_EXCEEDED"
    name: "Block high-frequency transactions"
    priority: 100
    conditions:
      - field: "account_velocity.txn_count_1h"
        operator: ">"
        value: 10
    action: "DECLINE"
    reason_code: "R001_VELOCITY_EXCEEDED"
    enabled: true
```

## Performance Requirements
- **Rule compilation:** YAML → compiled predicates at load time
- **Hot-reload:** Signed rule updates without service restart
- **Evaluation speed:** All active rules in ≤0.5ms p99
- **Memory efficient:** Compiled rules, no reflection in hot path

## Predicate Compilation
```go
type CompiledPredicate interface {
    Evaluate(req *AuthRequest, state *AccountState) bool
}

// Examples of compiled predicates
type VelocityPredicate struct {
    Field     string        // "account_velocity.txn_count_1h"
    Operator  string        // ">", ">=", "<", "<=", "==", "!="
    Threshold interface{}   // Comparison value
}
```

## Rule Governance
- **Signature verification:** Rules signed with private key, verified on load
- **Version control:** Git-based rule management with approval workflow
- **A/B testing:** Route subset of traffic to experimental rules
- **Audit trail:** All rule changes logged with timestamps and authors

## Testing Strategy
- **Unit tests:** Each rule type with known inputs/outputs
- **Performance tests:** Rule evaluation latency under load
- **Integration tests:** Rules + state + real transaction patterns
- **Regression tests:** Prevent rule changes from breaking existing logic