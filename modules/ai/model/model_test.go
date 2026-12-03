package model

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"writer/config"
)

// The limits are written as an author would write them, and read in any
// of the ways an author may.
func TestModelJSON(t *testing.T) {
	data, err := json.Marshal([]Model{{"a", 128_000, 8192, 80}, {"b", 1_000_000, 4000, 90}})
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"id":"a","context":"128K","max_output":8192,"compact_at":80},{"id":"b","context":"1M","max_output":"4K","compact_at":90}]`
	if string(data) != want {
		t.Fatalf("written as\n%s", data)
	}
	var got []Model
	in := `["kimi-k3",{"id":"qwen3","context":"1.5m"},{"id":"x","context":131072,"max_output":"8 k","compact_at":60}]`
	if err := json.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != Builtin("kimi-k3") || got[1] != (Model{"qwen3", 1_500_000, 4096, 80}) || got[2] != (Model{"x", 131072, 8000, 60}) {
		t.Fatalf("read as %+v", got)
	}
	for in, msg := range map[string]string{
		`[{"id":"x","context":"一百万"}]`:   `model: invalid numbers for model "x"`,
		`[{"id":"x","key":"secret"}]`:     "model: unsupported model fields",
		`[{"id":"x","compact_at":"80"}]`:  `model: invalid integer for model "x"`,
		`[123]`:                           "model: unsupported model fields",
	} {
		var m []Model
		if err := json.Unmarshal([]byte(in), &m); err == nil || err.Error() != msg {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestModelValidation(t *testing.T) {
	for msg, models := range map[string][]Model{
		"model: invalid output for model \"x\"":                  {{"x", 8000, 8000, 80}},
		"model: invalid threshold for model \"x\"":               {{"x", 8000, 4000, 96}},
		"model: invalid numbers for model \"x\"":                 {{"x", 8000, 0, 80}},
		"model: invalid duplicate for model \"x\"":               {Builtin("x"), Builtin("x")},
		"model: model id is empty or has surrounding whitespace": {Builtin(" x")},
	} {
		if err := validateModels(models); err == nil || err.Error() != msg {
			t.Errorf("%+v: %v", models, err)
		}
	}
	// Load says what is wrong with a model rather than that the JSON is invalid.
	path := config.AIPath(t.TempDir())
	prefix := `{"schema":1,"providers":[{"id":"local","name":"Local","base_url":"http://localhost:11434/v1","protocol":"chat","models":[{"id":"qwen3","context":"8K","max_output":`
	suffix := `}]}]}`
	for out, msg := range map[string]string{`"8K"`: `model: invalid output for model "qwen3"`, `"很多"`: `model: invalid numbers for model "qwen3"`} {
		if err := os.WriteFile(path, []byte(prefix+out+suffix), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("Load with max_output %q: %v", out, err)
		}
	}
}
