package toolcall

import (
	"encoding/json"
	"html"
	"strings"
	"unicode"
)

func parseToolCallInput(v any) map[string]any {
	switch x := v.(type) {
	case nil:
		return map[string]any{}
	case map[string]any:
		return x
	case string:
		raw := strings.TrimSpace(html.UnescapeString(x))
		if raw == "" {
			return map[string]any{}
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil && parsed != nil {
			repairPathLikeControlChars(parsed)
			return parsed
		}
		// Try to repair invalid backslashes (common in Windows paths output by models)
		repaired := repairInvalidJSONBackslashes(raw)
		if repaired != raw {
			if err := json.Unmarshal([]byte(repaired), &parsed); err == nil && parsed != nil {
				repairPathLikeControlChars(parsed)
				return parsed
			}
		}
		// Try to repair loose JSON in string argument as well
		repairedLoose := RepairLooseJSON(raw)
		if repairedLoose != raw {
			if err := json.Unmarshal([]byte(repairedLoose), &parsed); err == nil && parsed != nil {
				repairPathLikeControlChars(parsed)
				return parsed
			}
		}
		return map[string]any{"_raw": raw}
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return map[string]any{}
		}
		var parsed map[string]any
		if err := json.Unmarshal(b, &parsed); err == nil && parsed != nil {
			return parsed
		}
		return map[string]any{}
	}
}

func repairPathLikeControlChars(m map[string]any) {
	for k, v := range m {
		switch vv := v.(type) {
		case map[string]any:
			repairPathLikeControlChars(vv)
		case []any:
			for _, item := range vv {
				if child, ok := item.(map[string]any); ok {
					repairPathLikeControlChars(child)
				}
			}
		case string:
			if isPathLikeKey(k) && containsControlRune(vv) {
				m[k] = escapeControlRunes(vv)
			}
		}
	}
}

func isPathLikeKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	return strings.Contains(k, "path") || strings.Contains(k, "file") || strings.Contains(k, "dir")
}

func cleanPathLikeValue(s string) string {
	cleaned := strings.TrimSpace(s)

	if target, ok := markdownLinkTarget(cleaned); ok && looksPathLikeValue(target) {
		cleaned = target
	}

	cleaned = trimTrailingPathExplanation(cleaned)
	return trimPathDecorations(cleaned)
}

func trimPathDecorations(s string) string {
	for {
		before := s
		s = strings.TrimSpace(s)
		s = strings.Trim(s, "`\"'")
		s = strings.TrimSpace(s)
		if s == before {
			return s
		}
	}
}

func markdownLinkTarget(s string) (string, bool) {
	closeText := strings.Index(s, "](")
	if !strings.HasPrefix(s, "[") || closeText < 0 || !strings.HasSuffix(s, ")") {
		return "", false
	}
	return strings.TrimSpace(s[closeText+2 : len(s)-1]), true
}

func trimTrailingPathExplanation(s string) string {
	idx := strings.LastIndex(s, " (")
	if idx < 0 || !strings.HasSuffix(strings.TrimSpace(s), ")") {
		return s
	}
	prefix := strings.TrimSpace(s[:idx])
	prefix = strings.TrimRight(prefix, "`\"'")
	if pathEndsWithFileExtension(prefix) {
		return prefix
	}
	return s
}

func pathEndsWithFileExtension(s string) bool {
	lastSlash := strings.LastIndexAny(s, `/\\`)
	name := s[lastSlash+1:]
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return false
	}
	ext := name[dot+1:]
	if len(ext) > 10 {
		return false
	}
	for _, r := range ext {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func looksPathLikeValue(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.Contains(s, `:\`) || strings.Contains(s, "/") || strings.Contains(s, `\`)
}

func containsControlRune(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func escapeControlRunes(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch r {
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
