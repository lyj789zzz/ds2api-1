package toolcall

import (
	"encoding/json"
	"strconv"
	"strings"
)

type ToolArgumentRepairStats struct {
	OptionalNullRemoved        int
	OptionalPlaceholderRemoved int
	JSONArrayString            int
	BareStringArray            int
	EmptyObjectRemoved         int
	StringNumber               int
	StringBoolean              int
	PathValueCleaned           int
	AliasRenamed               int
}

func RepairParsedToolCallsWithSchemas(calls []ParsedToolCall, toolsRaw any) ([]ParsedToolCall, ToolArgumentRepairStats) {
	if len(calls) == 0 {
		return calls, ToolArgumentRepairStats{}
	}
	schemas := buildToolParameterSchemas(toolsRaw)
	if len(schemas) == 0 {
		return calls, ToolArgumentRepairStats{}
	}
	out := make([]ParsedToolCall, len(calls))
	copy(out, calls)
	var total ToolArgumentRepairStats
	for i := range out {
		if out[i].Input == nil {
			out[i].Input = map[string]any{}
		}
		schema, ok := schemas[strings.ToLower(strings.TrimSpace(out[i].Name))]
		if !ok || schema == nil {
			continue
		}
		stats := repairObjectAgainstSchema(out[i].Input, schema)
		total.add(stats)
	}
	return out, total
}

func (s ToolArgumentRepairStats) Changed() bool {
	return s.OptionalNullRemoved > 0 || s.OptionalPlaceholderRemoved > 0 || s.JSONArrayString > 0 || s.BareStringArray > 0 || s.EmptyObjectRemoved > 0 || s.StringNumber > 0 || s.StringBoolean > 0 || s.PathValueCleaned > 0 || s.AliasRenamed > 0
}

func (s *ToolArgumentRepairStats) add(other ToolArgumentRepairStats) {
	s.OptionalNullRemoved += other.OptionalNullRemoved
	s.OptionalPlaceholderRemoved += other.OptionalPlaceholderRemoved
	s.JSONArrayString += other.JSONArrayString
	s.BareStringArray += other.BareStringArray
	s.EmptyObjectRemoved += other.EmptyObjectRemoved
	s.StringNumber += other.StringNumber
	s.StringBoolean += other.StringBoolean
	s.PathValueCleaned += other.PathValueCleaned
	s.AliasRenamed += other.AliasRenamed
}

func buildToolParameterSchemas(toolsRaw any) map[string]map[string]any {
	tools, ok := toolsRaw.([]any)
	if !ok || len(tools) == 0 {
		return nil
	}
	out := map[string]map[string]any{}
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _, schemaRaw := ExtractToolMeta(tool)
		name = strings.ToLower(strings.TrimSpace(name))
		params, _ := schemaRaw.(map[string]any)
		if name == "" || len(params) == 0 {
			continue
		}
		out[name] = params
	}
	return out
}

func repairObjectAgainstSchema(args map[string]any, schema map[string]any) ToolArgumentRepairStats {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		return ToolArgumentRepairStats{}
	}
	required := schemaRequiredSet(schema)
	var stats ToolArgumentRepairStats
	for name, rawSchema := range props {
		value, exists := args[name]
		if !exists {
			continue
		}
		propSchema, _ := rawSchema.(map[string]any)
		if len(propSchema) == 0 {
			continue
		}
		if value == nil {
			if _, ok := required[name]; !ok {
				delete(args, name)
				stats.OptionalNullRemoved++
			}
			continue
		}
		if s, ok := value.(string); ok && isPathLikeKey(name) {
			if cleaned := cleanPathLikeValue(s); cleaned != s {
				value = cleaned
				args[name] = cleaned
				stats.PathValueCleaned++
			}
		}
		repaired, changed, childStats := repairValueAgainstSchema(value, propSchema)
		stats.add(childStats)
		if changed {
			args[name] = repaired
		}
	}
	return stats
}

func repairValueAgainstSchema(value any, schema map[string]any) (any, bool, ToolArgumentRepairStats) {
	var stats ToolArgumentRepairStats
	if schemaAllowsType(schema, "array") {
		switch v := value.(type) {
		case string:
			trimmed := strings.TrimSpace(v)
			var parsed []any
			if strings.HasPrefix(trimmed, "[") && json.Unmarshal([]byte(trimmed), &parsed) == nil {
				stats.JSONArrayString++
				return parsed, true, stats
			}
			if trimmed != "" {
				stats.BareStringArray++
				return []any{v}, true, stats
			}
		case map[string]any:
			if len(v) == 0 {
				stats.EmptyObjectRemoved++
				return []any{}, true, stats
			}
		case []any:
			itemsSchema, _ := schema["items"].(map[string]any)
			if len(itemsSchema) == 0 {
				return value, false, stats
			}
			changed := false
			out := make([]any, len(v))
			for i, item := range v {
				repaired, itemChanged, itemStats := repairValueAgainstSchema(item, itemsSchema)
				stats.add(itemStats)
				out[i] = repaired
				changed = changed || itemChanged
			}
			return out, changed, stats
		}
	}
	if schemaAllowsType(schema, "object") {
		obj, ok := value.(map[string]any)
		if !ok {
			return value, false, stats
		}
		childStats := repairObjectAgainstSchema(obj, schema)
		stats.add(childStats)
		return obj, childStats.Changed(), stats
	}
	if schemaAllowsType(schema, "number") || schemaAllowsType(schema, "integer") {
		s, ok := value.(string)
		if !ok {
			return value, false, stats
		}
		trimmed := strings.TrimSpace(strings.Trim(s, `"'`))
		if trimmed == "" {
			return value, false, stats
		}
		if schemaAllowsType(schema, "integer") {
			if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
				stats.StringNumber++
				return n, true, stats
			}
		}
		if n, err := strconv.ParseFloat(trimmed, 64); err == nil {
			stats.StringNumber++
			return n, true, stats
		}
	}
	if schemaAllowsType(schema, "boolean") {
		s, ok := value.(string)
		if !ok {
			return value, false, stats
		}
		switch strings.ToLower(strings.TrimSpace(strings.Trim(s, `"'`))) {
		case "true", "1", "yes", "y", "on":
			stats.StringBoolean++
			return true, true, stats
		case "false", "0", "no", "n", "off":
			stats.StringBoolean++
			return false, true, stats
		}
	}
	return value, false, stats
}

func schemaRequiredSet(schema map[string]any) map[string]struct{} {
	required := map[string]struct{}{}
	raw, ok := schema["required"].([]any)
	if !ok {
		return required
	}
	for _, item := range raw {
		name, _ := item.(string)
		name = strings.TrimSpace(name)
		if name != "" {
			required[name] = struct{}{}
		}
	}
	return required
}

func schemaAllowsType(schema map[string]any, want string) bool {
	switch raw := schema["type"].(type) {
	case string:
		return raw == want
	case []any:
		for _, item := range raw {
			if s, _ := item.(string); s == want {
				return true
			}
		}
	}
	if want == "object" && schema["properties"] != nil {
		return true
	}
	return false
}
