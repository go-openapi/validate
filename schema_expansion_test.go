// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// go-openapi/runtime builds one validator for a body parameter, and shares it between requests.
// Run this test with -race.
func TestSchemaValidator_ConcurrentRecursiveSchema(t *testing.T) {
	const (
		objects = `{"c": {"c": {"c": {"c": {}}}}}`
		arrays  = `{"c": [{"c": [{"c": [{"c": []}]}]}]}`
	)

	for _, tc := range []struct {
		name, schema, valid, invalid string
	}{
		{"properties", `"properties": {"c": {"$ref": "#/definitions/Node"}}`, objects, `{"c": {"c": {"c": 1}}}`},
		{"patternProperties", `"patternProperties": {"^c$": {"$ref": "#/definitions/Node"}}`, objects, `{"c": {"c": {"c": 1}}}`},
		{"additionalProperties", `"additionalProperties": {"$ref": "#/definitions/Node"}`, objects, `{"c": {"c": {"c": 1}}}`},
		{"allOf", `"properties": {"c": {"allOf": [{"$ref": "#/definitions/Node"}]}}`, objects, `{"c": {"c": {"c": 1}}}`},
		{"with an id", `"id": "node.json", "properties": {"c": {"$ref": "#/definitions/Node"}}`, `{"c": {}}`, `{"c": 1}`},
		{"items", `"properties": {"c": {"type": "array", "items": {"$ref": "#/definitions/Node"}}}`, arrays, `{"c": [{"c": [1]}]}`},
		{"tuple", `"properties": {"c": {"type": "array", "items": [{"$ref": "#/definitions/Node"}]}}`, arrays, `{"c": [{"c": [1]}]}`},
		{
			"additionalItems", `"properties": {"c": {"type": "array", "items": [{}], "additionalItems": {"$ref": "#/definitions/Node"}}}`,
			`{"c": [1, {"c": [1, {}]}]}`, `{"c": [1, {"c": [1, 1]}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := new(spec.Swagger)
			require.NoError(t, json.Unmarshal([]byte(enumDoc(`{"Node": {"type": "object", `+tc.schema+`}}`)), root))
			if tc.name == "with an id" {
				// the id changes the location of "#"
				node := root.Definitions["Node"]
				node.Definitions = spec.Definitions{"Node": *new(spec.Schema).Typed("object", "")}
				root.Definitions["Node"] = node
			}
			node := root.Definitions["Node"]
			before, err := json.Marshal(root)
			require.NoError(t, err)

			var valid, invalid any
			require.NoError(t, json.Unmarshal([]byte(tc.valid), &valid))
			require.NoError(t, json.Unmarshal([]byte(tc.invalid), &invalid))

			validator := NewSchemaValidator(&node, root, "", strfmt.Default)
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					for range 5 {
						assert.Empty(t, validator.Validate(valid).Errors)
						assert.NotEmpty(t, validator.Validate(invalid).Errors)
					}
				})
			}
			wg.Wait()

			after, err := json.Marshal(root)
			require.NoError(t, err)
			assert.JSONEqT(t, string(before), string(after))
		})
	}
}

// The expansion of a $ref is computed once, whatever the size of the data.
func TestExpansionCache(t *testing.T) {
	root := new(spec.Swagger)
	require.NoError(t, json.Unmarshal([]byte(enumDoc(
		`{"Node": {"type": "object", "properties": {"c": {"type": "array", "items": {"$ref": "#/definitions/Node"}}}}}`)), root))

	var opts SchemaValidatorOptions
	opts.expansions = new(expansionCache)
	ref := spec.RefSchema("#/definitions/Node")

	first, _, _ := prepareSchema(ref, root, &opts)
	second, _, _ := prepareSchema(spec.RefSchema("#/definitions/Node"), root, &opts)
	assert.Same(t, first, second)
	assert.Equal(t, "#/definitions/Node", ref.Ref.String())

	uncached, _, _ := prepareSchema(ref, root, nil)
	assert.Equal(t, first, uncached)
}

func TestMetaSchemaFor(t *testing.T) {
	first := NewSpecValidator(spec.MustLoadSwagger20Schema(), strfmt.Default)
	second := NewSpecValidator(spec.MustLoadSwagger20Schema(), strfmt.Default)
	assert.Same(t, first.schema, second.schema)
	assert.Same(t, first.schemaOptions.expansions, second.schemaOptions.expansions)

	custom := spec.MustLoadSwagger20Schema()
	custom.Required = nil
	other := NewSpecValidator(custom, strfmt.Default)
	assert.Same(t, custom, other.schema)
	assert.NotSame(t, first.schemaOptions.expansions, other.schemaOptions.expansions)
}

// The spec validators share the expanded meta-schema. Run this test with -race.
func TestSpecValidator_Concurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			doc := loadEnumDoc(t, enumDoc(`{"Node": {"type": "object", "properties": {"n": {"$ref": "#/definitions/Node"}}, "default": {"n": {}}}}`))
			res, _ := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
			assert.Empty(t, res.Errors)

			doc = loadEnumDoc(t, enumDoc(`{"Node": {"type": "unknown"}}`))
			res, _ = NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
			assert.NotEmpty(t, res.Errors)
		})
	}
	wg.Wait()

	before, err := json.Marshal(spec.MustLoadSwagger20Schema())
	require.NoError(t, err)
	after, err := json.Marshal(swagger20MetaSchema().schema)
	require.NoError(t, err)
	assert.JSONEqT(t, string(before), string(after))
}

// The definitions next to a $ref at the root are still needed to resolve a recursive $ref in the data.
func TestAgainstSchema_RecursiveRootRef(t *testing.T) {
	const jazon = `{
		"$ref": "#/definitions/Folder",
		"definitions": {
			"Folder": {
				"type": "object",
				"properties": {
					"name": {"type": "string"},
					"folders": {"type": "array", "items": {"$ref": "#/definitions/Folder"}}
				}
			}
		}
	}`
	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(jazon), schema))

	nested := func(name any) any {
		return map[string]any{"folders": []any{map[string]any{"folders": []any{map[string]any{"name": name}}}}}
	}

	require.NoError(t, AgainstSchema(schema, nested("x"), strfmt.Default))

	err := AgainstSchema(schema, nested(1), strfmt.Default)
	require.Error(t, err)
	assert.ErrorContains(t, err, "folders.0.folders.0.name")

	// the schema of the caller is not modified
	after, err := json.Marshal(schema)
	require.NoError(t, err)
	assert.JSONEqT(t, jazon, string(after))
}
