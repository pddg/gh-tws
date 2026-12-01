// Package settings builds the contents of Claude Code's settings.local.json.
package settings

import "maps"

// Merge deep-merges src into dst and returns the result. Neither argument is
// modified.
//
//   - objects are merged recursively
//   - arrays are concatenated, dropping elements already present
//   - any other value in src replaces the one in dst
func Merge(dst, src map[string]any) map[string]any {
	out := make(map[string]any, len(dst)+len(src))
	maps.Copy(out, dst)
	for k, sv := range src {
		dv, ok := out[k]
		if !ok {
			out[k] = sv
			continue
		}
		switch s := sv.(type) {
		case map[string]any:
			if d, ok := dv.(map[string]any); ok {
				out[k] = Merge(d, s)
				continue
			}
		case []any:
			if d, ok := dv.([]any); ok {
				out[k] = appendUnique(d, s)
				continue
			}
		}
		out[k] = sv
	}
	return out
}

func appendUnique(dst, src []any) []any {
	out := append([]any{}, dst...)
	for _, s := range src {
		if !containsValue(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// containsValue only deduplicates comparable scalars; objects and arrays are
// always appended.
func containsValue(list []any, v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return false
	}
	for _, e := range list {
		switch e.(type) {
		case map[string]any, []any:
			continue
		}
		if e == v {
			return true
		}
	}
	return false
}
