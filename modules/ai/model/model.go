package model

import (
	"bytes"
	"encoding/json"
	"strings"

	"writer/modules/ai/tokens"
)

// Model is a model of a provider and the room it works in.
type Model struct {
	ID string
	// Window is the most tokens one request may take in and give out
	// together; Output is how many of them the reply may use.
	Window, Output int
	// CompactAt is the percent of Window at which a talk is compacted.
	CompactAt int
}

// Input is what a request may send: the window less the reply's share.
func (m Model) Input() int { return m.Window - m.Output }

// IDs are the model IDs of models.
func IDs(models []Model) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = m.ID
	}
	return out
}

// Model is the model id of the provider providerID as configured, or as
// Builtin has it when the provider does not list it.
func (c Config) Model(providerID, id string) Model {
	for _, p := range c.Providers {
		if p.ID != providerID {
			continue
		}
		for _, m := range p.Models {
			if m.ID == id {
				return m
			}
		}
	}
	return Builtin(id)
}

// modelJSON is a model as ai.json writes it: the two limits as
// tokens.Format writes them, digits as numbers.
type modelJSON struct {
	ID        string `json:"id"`
	Window    any    `json:"context"`
	Output    any    `json:"max_output"`
	CompactAt int    `json:"compact_at"`
}

func jsonCount(n int) any {
	s := tokens.Format(n)
	if strings.HasSuffix(s, "K") || strings.HasSuffix(s, "M") {
		return s
	}
	return n
}

func (m Model) MarshalJSON() ([]byte, error) {
	return json.Marshal(modelJSON{m.ID, jsonCount(m.Window), jsonCount(m.Output), m.CompactAt})
}

// errModelFields survives JSON decoding without being classified as syntax.
var errModelFields = ErrModelFields

// UnmarshalJSON reads a model written as MarshalJSON writes it, or as a bare
// model ID string, or as an object with integer or token-formatted limits.
// Omitted fields default to Builtin(id).
func (m *Model) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return errModelFields
	}
	if trimmed[0] == '"' {
		var bare string
		if err := json.Unmarshal(trimmed, &bare); err != nil {
			return errModelFields
		}
		*m = Builtin(strings.TrimSpace(bare))
		return nil
	}
	if trimmed[0] != '{' {
		return errModelFields
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return errModelFields
	}
	for k := range obj {
		switch k {
		case "id", "context", "max_output", "compact_at":
		default:
			return errModelFields
		}
	}
	var id string
	if rawID, ok := obj["id"]; ok {
		if err := json.Unmarshal(rawID, &id); err != nil {
			return errModelFields
		}
	}
	*m = Builtin(strings.TrimSpace(id))
	for _, f := range []struct {
		key string
		to  *int
	}{{"context", &m.Window}, {"max_output", &m.Output}} {
		raw, ok := obj[f.key]
		if !ok {
			continue
		}
		v, err := parseModelCount(raw, m.ID)
		if err != nil {
			return err
		}
		*f.to = v
	}
	if rawAt, ok := obj["compact_at"]; ok {
		rawTrimmed := bytes.TrimSpace(rawAt)
		var at int
		if string(rawTrimmed) == "null" || json.Unmarshal(rawTrimmed, &at) != nil {
			return &LimitsError{ID: m.ID, Rule: "integer"}
		}
		m.CompactAt = at
	}
	return nil
}

func parseModelCount(raw json.RawMessage, id string) (int, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || string(b) == "null" {
		return 0, &LimitsError{ID: id, Rule: "numbers"}
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return 0, &LimitsError{ID: id, Rule: "numbers"}
		}
		v, ok := tokens.Parse(s)
		if !ok {
			return 0, &LimitsError{ID: id, Rule: "numbers"}
		}
		return v, nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil || n < 1 {
		return 0, &LimitsError{ID: id, Rule: "numbers"}
	}
	return n, nil
}

// validateModels checks the models of a provider: each has an ID of its
// own, a reply shorter than the window, and a threshold between half and
// nineteen twentieths of it.
func validateModels(models []Model) error {
	seen := map[string]bool{}
	for _, m := range models {
		switch {
		case strings.TrimSpace(m.ID) == "" || m.ID != strings.TrimSpace(m.ID):
			return ErrModelID
		case seen[m.ID]:
			return &LimitsError{ID: m.ID, Rule: "duplicate"}
		case m.Window < 1 || m.Output < 1:
			return &LimitsError{ID: m.ID, Rule: "numbers"}
		case m.Output >= m.Window:
			return &LimitsError{ID: m.ID, Rule: "output"}
		case m.CompactAt < 50 || m.CompactAt > 95:
			return &LimitsError{ID: m.ID, Rule: "threshold"}
		}
		seen[m.ID] = true
	}
	return nil
}
