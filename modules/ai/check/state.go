package check

import (
	"encoding/json"
	"fmt"
)

func pendingKey(k checkKey) string { return fmt.Sprint(k) }

// LoadState restores check timing preferences from per-book module state.
func (a *Panel) LoadState(s map[string]json.RawMessage) {
	if raw, ok := s["checkWhen"]; ok {
		_ = json.Unmarshal(raw, &a.State.When)
	}
}

// SaveState persists check timing preferences to per-book module state.
func (a *Panel) SaveState() map[string]json.RawMessage {
	b, _ := json.Marshal(a.State.When)
	return map[string]json.RawMessage{"checkWhen": b}
}
