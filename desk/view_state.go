package desk

import (
	"bytes"
	"encoding/json"

	"writer/config"
	"writer/ext"
)

type viewStateStore struct{ a *App }

func (s viewStateStore) LoadState(b ext.Book, id string) map[string]json.RawMessage {
	p := s.a.readPrefs(config.BookStatePath(b.Dir))
	var state map[string]json.RawMessage
	_ = json.Unmarshal(p.Extensions[id], &state)
	return state
}

func (s viewStateStore) SaveState(b ext.Book, id string, state map[string]json.RawMessage) {
	path := config.BookStatePath(b.Dir)
	s.a.stateMu.Lock()
	p := s.a.readPrefsLocked(path, s.a.extensionError)
	if p.Extensions == nil {
		p.Extensions = map[string]json.RawMessage{}
	}
	raw, _ := json.Marshal(state)
	if bytes.Equal(p.Extensions[id], raw) {
		s.a.stateMu.Unlock()
		return
	}
	p.Extensions[id] = raw
	err := s.a.writePrefsLocked(p, path)
	s.a.stateMu.Unlock()
	s.a.warn(err)
}
