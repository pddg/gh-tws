package settings

import (
	"encoding/json"
	"reflect"
	"testing"
)

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMerge(t *testing.T) {
	defaults := decode(t, `{
		"permissions": {"allow": ["Bash(go test:*)"], "additionalDirectories": ["/shared"]},
		"sandbox": {"enabled": true, "filesystem": {"allowWrite": ["~/.cache"]}},
		"model": "opus"
	}`)
	generated := decode(t, `{
		"permissions": {"additionalDirectories": ["/shared", "/repo/a"]},
		"sandbox": {"filesystem": {"allowWrite": ["/repo/a/.git"]}}
	}`)
	want := decode(t, `{
		"permissions": {"allow": ["Bash(go test:*)"], "additionalDirectories": ["/shared", "/repo/a"]},
		"sandbox": {"enabled": true, "filesystem": {"allowWrite": ["~/.cache", "/repo/a/.git"]}},
		"model": "opus"
	}`)

	got := Merge(defaults, generated)
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		t.Errorf("Merge() = %s", gj)
	}

	// Inputs must stay untouched so the config defaults can be reused.
	if dirs := defaults["permissions"].(map[string]any)["additionalDirectories"].([]any); len(dirs) != 1 {
		t.Errorf("defaults were modified: %v", dirs)
	}
}

func TestMergeTypeMismatchPrefersSrc(t *testing.T) {
	got := Merge(decode(t, `{"a": ["x"]}`), decode(t, `{"a": {"b": 1}}`))
	if _, ok := got["a"].(map[string]any); !ok {
		t.Errorf("got %v, want src value", got["a"])
	}
}
