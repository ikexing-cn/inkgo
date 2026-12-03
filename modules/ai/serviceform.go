package ai

import (
	"strconv"
	"strings"

	"writer/modules"
	"writer/modules/ai/aitext"
	"writer/modules/ai/backend"
	"writer/modules/ai/tokens"
)

// ServiceForm owns one editable model service draft on the frame thread.
type ServiceForm struct {
	ProviderID string
	Provider   backend.Provider
	Key        string
	Limits     []LimitRow
	LimitKeys  int
	Edit       string
	Shown      string
	Generation uint64
}

// Close resets the form and invalidates pending fetches.
func (f *ServiceForm) Close() {
	*f = ServiceForm{LimitKeys: f.LimitKeys, Generation: f.Generation + 1}
}

// New initializes a blank service form.
func (f *ServiceForm) New() {
	f.Close()
	f.Provider.Protocol, f.Edit = "chat", "+"
}

func (f *ServiceForm) load(p backend.Provider) {
	f.Close()
	f.ProviderID, f.Provider = p.ID, p
	f.setModels(p.Models)
}

func (f *ServiceForm) setModels(models []backend.Model) {
	f.Limits = nil
	for _, m := range models {
		f.Limits = append(f.Limits, f.LimitRow(m))
	}
}

// LimitRow creates a keyed editable limit row for model m.
func (f *ServiceForm) LimitRow(m backend.Model) LimitRow {
	f.LimitKeys++
	return LimitRow{f.LimitKeys, m.ID, tokens.Format(m.Window), tokens.Format(m.Output), strconv.Itoa(m.CompactAt)}
}

// LimitRow holds editable limits text for one model row.
type LimitRow struct {
	Key                    int
	ID, Window, Output, At string
}

func (f *ServiceForm) models() ([]backend.Model, error) {
	var out []backend.Model
	for _, r := range f.Limits {
		id := strings.TrimSpace(r.ID)
		if id == "" {
			continue
		}
		window, _ := tokens.Parse(r.Window)
		output, _ := tokens.Parse(r.Output)
		at, err := strconv.Atoi(strings.TrimSpace(r.At))
		if err != nil {
			at = -1
		}
		out = append(out, backend.Model{ID: id, Window: window, Output: output, CompactAt: at})
	}
	for _, rule := range []struct {
		bad  func(m backend.Model) bool
		rule string
	}{
		{func(m backend.Model) bool { return m.Window == 0 || m.Output == 0 }, "numbers"},
		{func(m backend.Model) bool { return m.CompactAt < 0 }, "integer"},
		{func(m backend.Model) bool { return m.Output >= m.Window }, "output"},
		{func(m backend.Model) bool { return m.CompactAt < 50 || m.CompactAt > 95 }, "threshold"},
	} {
		for _, m := range out {
			if rule.bad(m) {
				return nil, &modules.SetupError{Err: &modelRuleError{id: m.ID, rule: rule.rule}}
			}
		}
	}
	return out, nil
}

func (f *ServiceForm) value(settings backend.Settings) (backend.Provider, backend.Problems) {
	p := f.Provider
	p.ID = strings.TrimSpace(p.ID)
	if f.ProviderID == "" && p.ID == "" {
		p.ID = IdFrom(p.Name)
	}
	models, err := f.models()
	p.Models = models
	bad := settings.Check(p)
	if err != nil {
		bad.Models = err
	}
	if f.ProviderID == "" {
		for _, q := range settings.Providers() {
			if q.ID == p.ID {
				bad.ID = &providerIDTakenError{name: providerLabel(q)}
			}
		}
	}
	return p, bad
}

// IdFrom builds a normalized provider ID from display name.
func IdFrom(name string) string {
	var id []rune
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', len(id) > 0 && (r >= '0' && r <= '9' || r == '-' || r == '_'):
			id = append(id, r)
		case len(id) > 0 && r == ' ' && id[len(id)-1] != '-':
			id = append(id, '-')
		}
	}
	return strings.TrimRight(string(id), "-_")
}

func (a *Module) errorText(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := err.(*modules.SetupError); ok {
		return a.errorText(e.Err)
	}
	if text, ok := formErrorText(err, a.errorText); ok {
		return text
	}
	if text, ok := aitext.Text(err); ok {
		return text
	}
	return err.Error()
}
