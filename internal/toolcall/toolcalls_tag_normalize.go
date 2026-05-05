package toolcall

import "strings"

// NormalizeChineseXMLTags rewrites Chinese-localized XML tags to canonical English
// form. It only modifies text inside <...> tag boundaries; prose outside tags and
// content inside CDATA sections or XML comments are preserved verbatim.
//
//	工具栏 → tool_calls
//	工具调用 → invoke
//	参数 → parameter
//	名=  → name=
//	名 = → name =
func NormalizeChineseXMLTags(text string) string {
	if text == "" {
		return ""
	}
	if !strings.Contains(text, "\u5de5\u5177\u680f") &&
		!strings.Contains(text, "\u5de5\u5177\u8c03\u7528") &&
		!strings.Contains(text, "\u53c2\u6570") &&
		!strings.Contains(text, "\u540d=") &&
		!strings.Contains(text, "\u540d =") {
		return text
	}

	lower := strings.ToLower(text)
	var b strings.Builder
	b.Grow(len(text))

	for i := 0; i < len(text); {
		next, advanced, blocked := skipXMLIgnoredSection(text, lower, i)
		if blocked {
			b.WriteString(text[i:])
			break
		}
		if advanced {
			b.WriteString(text[i:next])
			i = next
			continue
		}

		if text[i] == '<' {
			end := findXMLTagEnd(text, i)
			if end >= 0 {
				tagContent := text[i : end+1]
				replaced := replaceChineseInTag(tagContent)
				b.WriteString(replaced)
				i = end + 1
				continue
			}
		}

		b.WriteByte(text[i])
		i++
	}

	result := b.String()
	if result == text {
		return text
	}
	return result
}

func replaceChineseInTag(tag string) string {
	s := tag
	s = strings.ReplaceAll(s, "\u5de5\u5177\u680f", "tool_calls")
	s = strings.ReplaceAll(s, "\u5de5\u5177\u8c03\u7528", "invoke")
	s = strings.ReplaceAll(s, "\u53c2\u6570", "parameter")
	s = strings.ReplaceAll(s, "\u540d=", "name=")
	s = strings.ReplaceAll(s, "\u540d =", "name =")
	return s
}

// RemapToolParameterNames remaps known-wrong parameter names inside tool call XML.
// Currently it remaps content→command inside Bash/shell/tool invoke contexts.
// The remapping is context-aware: only <parameter> tags nested inside an <invoke>
// whose name attribute contains "bash", "shell", "terminal", or "cmd" are affected.
func RemapToolParameterNames(text string) string {
	if text == "" {
		return ""
	}
	if !strings.Contains(text, `name="content"`) &&
		!strings.Contains(text, `name='content'`) {
		return text
	}

	lower := strings.ToLower(text)
	var b strings.Builder
	b.Grow(len(text))
	var shellStack []bool

	for i := 0; i < len(text); {
		next, advanced, blocked := skipXMLIgnoredSection(text, lower, i)
		if blocked {
			b.WriteString(text[i:])
			break
		}
		if advanced {
			b.WriteString(text[i:next])
			i = next
			continue
		}

		if text[i] != '<' {
			b.WriteByte(text[i])
			i++
			continue
		}

		if strings.HasPrefix(lower[i:], "</invoke") && hasXMLTagBoundary(text, i+len("</invoke")) {
			end := findXMLTagEnd(text, i)
			if end >= 0 {
				b.WriteString(text[i : end+1])
				i = end + 1
				if len(shellStack) > 0 {
					shellStack = shellStack[:len(shellStack)-1]
				}
				continue
			}
		}

		if strings.HasPrefix(lower[i:], "<invoke") && hasXMLTagBoundary(text, i+len("<invoke")) {
			end := findXMLTagEnd(text, i)
			if end >= 0 {
				tagAttrs := text[i+len("<invoke") : end]
				isShell := invokeNameIsShell(tagAttrs)
				shellStack = append(shellStack, isShell)
				b.WriteString(text[i : end+1])
				i = end + 1
				continue
			}
		}

		if strings.HasPrefix(lower[i:], "<parameter") && hasXMLTagBoundary(text, i+len("<parameter")) {
			end := findXMLTagEnd(text, i)
			if end >= 0 {
				tagContent := text[i : end+1]
				if len(shellStack) > 0 && shellStack[len(shellStack)-1] {
					tagContent = remapContentToCommandInTag(tagContent)
				}
				b.WriteString(tagContent)
				i = end + 1
				continue
			}
		}

		b.WriteByte(text[i])
		i++
	}

	result := b.String()
	if result == text {
		return text
	}
	return result
}

func invokeNameIsShell(attrs string) bool {
	name := extractInvokeName(attrs)
	lower := strings.ToLower(name)
	return strings.Contains(lower, "bash") ||
		strings.Contains(lower, "shell") ||
		strings.Contains(lower, "terminal") ||
		strings.Contains(lower, "cmd")
}

func extractInvokeName(attrs string) string {
	lower := strings.ToLower(attrs)
	if idx := strings.Index(lower, `name="`); idx >= 0 {
		start := idx + len(`name="`)
		if end := strings.IndexByte(attrs[start:], '"'); end >= 0 {
			return attrs[start : start+end]
		}
	}
	if idx := strings.Index(lower, `name='`); idx >= 0 {
		start := idx + len(`name='`)
		if end := strings.IndexByte(attrs[start:], '\''); end >= 0 {
			return attrs[start : start+end]
		}
	}
	return ""
}

func remapContentToCommandInTag(tag string) string {
	s := tag
	s = strings.ReplaceAll(s, `name="content"`, `name="command"`)
	s = strings.ReplaceAll(s, `name ="content"`, `name ="command"`)
	s = strings.ReplaceAll(s, `name = "content"`, `name = "command"`)
	s = strings.ReplaceAll(s, `name='content'`, `name='command'`)
	s = strings.ReplaceAll(s, `name ='content'`, `name ='command'`)
	s = strings.ReplaceAll(s, `name = 'content'`, `name = 'command'`)
	return s
}