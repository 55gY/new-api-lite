package claude

import (
	"reflect"
	"slices"
)

// topLevelUnionKeys are the schema combinators Claude rejects at the top level
// of input_schema ("input_schema does not support oneOf, allOf, or anyOf at the
// top level").
var topLevelUnionKeys = []string{"oneOf", "anyOf", "allOf"}

// claudeInputSchemaFromParameters returns function parameters as a Claude
// input_schema, adding type and properties when they are missing or null.
// A top-level oneOf, anyOf or allOf is flattened into one object schema (see
// flattenClaudeTopLevelUnion) and its keywords are returned in flattened.
// Otherwise the parameters are copied as-is.
func claudeInputSchemaFromParameters(params map[string]any) (map[string]any, []string) {
	schema := make(map[string]any, len(params)+2)
	for key, value := range params {
		schema[key] = value
	}
	if flattened := flattenClaudeTopLevelUnion(schema); len(flattened) > 0 {
		return schema, flattened
	}
	if schema["type"] == nil {
		schema["type"] = "object"
	}
	if schema["properties"] == nil {
		schema["properties"] = map[string]any{}
	}
	return schema, nil
}

// flattenClaudeTopLevelUnion rewrites a schema whose top level is a oneOf,
// anyOf or allOf into a single object schema Claude accepts:
//
//   - properties of the top level and of every branch are merged; a name
//     whose schemas differ becomes a nested anyOf of the distinct schemas;
//   - required is the top level's required plus, per keyword, the
//     intersection of the branches' required for oneOf/anyOf and the union
//     for allOf;
//   - the union keywords are removed and type is set to "object"; every other
//     top-level keyword (description, additionalProperties, ...) is kept.
//
// The schema is left unchanged, with flattened nil, when no union keyword is
// present at the top level.
func flattenClaudeTopLevelUnion(schema map[string]any) []string {
	var flattened []string
	for _, key := range topLevelUnionKeys {
		if _, ok := schema[key]; ok {
			flattened = append(flattened, key)
		}
	}
	if len(flattened) == 0 {
		return nil
	}

	var names []string
	variants := map[string][]any{}
	addProperties := func(object map[string]any) {
		props, _ := object["properties"].(map[string]any)
		for name, value := range props {
			existing, seen := variants[name]
			if !seen {
				names = append(names, name)
			}
			if !slices.ContainsFunc(existing, func(other any) bool {
				return reflect.DeepEqual(other, value)
			}) {
				variants[name] = append(existing, value)
			}
		}
	}
	required := stringSlice(schema["required"])
	addProperties(schema)
	for _, key := range flattened {
		branches, _ := schema[key].([]any)
		var branchRequired []string
		first := true
		for _, branch := range branches {
			branchMap, _ := branch.(map[string]any)
			if branchMap == nil {
				branchMap = map[string]any{}
			}
			addProperties(branchMap)
			branchNames := stringSlice(branchMap["required"])
			switch {
			case key == "allOf":
				branchRequired = appendMissing(branchRequired, branchNames...)
			case first:
				branchRequired = branchNames
			default:
				branchRequired = slices.DeleteFunc(branchRequired, func(name string) bool { return !slices.Contains(branchNames, name) })
			}
			first = false
		}
		required = appendMissing(required, branchRequired...)
	}

	properties := make(map[string]any, len(names))
	for _, name := range names {
		if schemas := variants[name]; len(schemas) == 1 {
			properties[name] = schemas[0]
		} else {
			properties[name] = map[string]any{"anyOf": schemas}
		}
	}

	for _, key := range flattened {
		delete(schema, key)
	}
	schema["type"] = "object"
	schema["properties"] = properties
	if len(required) == 0 {
		delete(schema, "required")
	} else {
		schema["required"] = required
	}
	return flattened
}

func stringSlice(value any) []string {
	switch items := value.(type) {
	case []any:
		var values []string
		for _, item := range items {
			if s, ok := item.(string); ok {
				values = appendMissing(values, s)
			}
		}
		return values
	case []string:
		return appendMissing(nil, items...)
	default:
		return nil
	}
}

func appendMissing(values []string, items ...string) []string {
	for _, item := range items {
		if !slices.Contains(values, item) {
			values = append(values, item)
		}
	}
	return values
}
