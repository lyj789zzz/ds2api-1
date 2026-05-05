package toolcall

import "testing"

func TestRepairParsedToolCallsWithSchemasRepairsCommonHarnessShapes(t *testing.T) {
	tools := []any{
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": "read_files",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"paths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"limit": map[string]any{"type": "number"},
						"nested": map[string]any{"type": "array", "items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"values": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							},
						}},
						"empty": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
					"required": []any{"paths"},
				},
			},
		},
	}
	calls := []ParsedToolCall{{
		Name: "read_files",
		Input: map[string]any{
			"paths":  "[\"a\",\"b\"]",
			"tags":   "single",
			"limit":  nil,
			"nested": []any{map[string]any{"values": "[\"x\",\"y\"]"}},
			"empty":  map[string]any{},
		},
	}}

	repaired, stats := RepairParsedToolCallsWithSchemas(calls, tools)
	if !stats.Changed() {
		t.Fatalf("expected repair stats to report changes")
	}
	input := repaired[0].Input
	paths, ok := input["paths"].([]any)
	if !ok || len(paths) != 2 || paths[0] != "a" || paths[1] != "b" {
		t.Fatalf("expected JSON array string to parse, got %#v", input["paths"])
	}
	tags, ok := input["tags"].([]any)
	if !ok || len(tags) != 1 || tags[0] != "single" {
		t.Fatalf("expected bare string to wrap, got %#v", input["tags"])
	}
	if _, exists := input["limit"]; exists {
		t.Fatalf("expected optional null field to be removed, got %#v", input)
	}
	empty, ok := input["empty"].([]any)
	if !ok || len(empty) != 0 {
		t.Fatalf("expected empty object placeholder to become empty array, got %#v", input["empty"])
	}
	nested, ok := input["nested"].([]any)
	if !ok || len(nested) != 1 {
		t.Fatalf("expected nested array to remain, got %#v", input["nested"])
	}
	nestedObj, ok := nested[0].(map[string]any)
	if !ok {
		t.Fatalf("expected nested item object, got %#v", nested[0])
	}
	values, ok := nestedObj["values"].([]any)
	if !ok || len(values) != 2 || values[0] != "x" || values[1] != "y" {
		t.Fatalf("expected nested JSON array string to parse, got %#v", nestedObj["values"])
	}
}

func TestRepairParsedToolCallsWithSchemasKeepsRequiredNull(t *testing.T) {
	tools := []any{map[string]any{"function": map[string]any{
		"name": "read_files",
		"parameters": map[string]any{
			"type":       "object",
			"properties": map[string]any{"paths": map[string]any{"type": "array"}},
			"required":   []any{"paths"},
		},
	}}}
	calls := []ParsedToolCall{{Name: "read_files", Input: map[string]any{"paths": nil}}}

	repaired, stats := RepairParsedToolCallsWithSchemas(calls, tools)
	if stats.Changed() {
		t.Fatalf("did not expect required null to be removed")
	}
	if _, exists := repaired[0].Input["paths"]; !exists {
		t.Fatalf("expected required null field to remain")
	}
}

func TestRepairParsedToolCallsWithSchemasCoercesScalarStrings(t *testing.T) {
	tools := []any{map[string]any{"function": map[string]any{
		"name": "configure",
		"parameters": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limit":   map[string]any{"type": "integer"},
				"ratio":   map[string]any{"type": "number"},
				"enabled": map[string]any{"type": "boolean"},
			},
		},
	}}}
	calls := []ParsedToolCall{{Name: "configure", Input: map[string]any{
		"limit":   `"30"`,
		"ratio":   "0.75",
		"enabled": "yes",
	}}}

	repaired, stats := RepairParsedToolCallsWithSchemas(calls, tools)
	if stats.StringNumber != 2 || stats.StringBoolean != 1 {
		t.Fatalf("expected scalar coercion stats, got %#v", stats)
	}
	input := repaired[0].Input
	if input["limit"] != int64(30) {
		t.Fatalf("expected integer limit, got %#v", input["limit"])
	}
	if input["ratio"] != 0.75 {
		t.Fatalf("expected float ratio, got %#v", input["ratio"])
	}
	if input["enabled"] != true {
		t.Fatalf("expected boolean enabled, got %#v", input["enabled"])
	}
}

func TestRepairParsedToolCallsWithSchemasCleansPathValues(t *testing.T) {
	tools := []any{map[string]any{"function": map[string]any{
		"name": "read_path",
		"parameters": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"file_path": map[string]any{"type": "string"},
				"dir":       map[string]any{"type": "string"},
			},
		},
	}}}
	calls := []ParsedToolCall{{Name: "read_path", Input: map[string]any{
		"file_path": "`/tmp/config.json` (the config file)",
		"dir":       "[workspace](./src)",
	}}}

	repaired, stats := RepairParsedToolCallsWithSchemas(calls, tools)
	if stats.PathValueCleaned != 2 {
		t.Fatalf("expected two path cleanups, got %#v", stats)
	}
	input := repaired[0].Input
	if input["file_path"] != "/tmp/config.json" {
		t.Fatalf("expected cleaned file_path, got %#v", input["file_path"])
	}
	if input["dir"] != "./src" {
		t.Fatalf("expected markdown target dir, got %#v", input["dir"])
	}
}
