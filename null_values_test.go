// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// nullItemsDoc declares an array parameter and an array header. The default value of both holds a null.
func nullItemsDoc(items string) string {
	array := `"type": "array", "items": ` + items + `, "default": [null]`

	return `{
  "swagger": "2.0", "info": {"title": "t", "version": "1"},
  "paths": {"/a": {"get": {
    "operationId": "getA",
    "parameters": [{"name": "q", "in": "query", ` + array + `}],
    "responses": {"200": {"description": "ok", "headers": {"X-A": {` + array + `}}}}
  }}}
}`
}

func TestNullValues_SimpleItems(t *testing.T) {
	doc := loadEnumDoc(t, nullItemsDoc(`{"type": "string"}`))
	res, _ := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)

	got := make(map[string]string)
	for _, located := range res.LocatedErrors() {
		got[located.Pointer] = located.Err.Error()
	}
	assert.Equal(t, `q.0 in query must be of type string: "null"`, got["/paths/~1a/get/parameters/0/default"])
	assert.Equal(t, `X-A.0 in response must be of type string: "null"`, got["/paths/~1a/get/responses/200/headers/X-A/default"])
}

func TestNullValues_NullableExtensions(t *testing.T) {
	const definitions = `"S": {"type": "string"}, "N": {"type": "string", "x-nullable": true}`

	for _, tc := range []struct {
		name   string
		schema string // the schema of D
		value  string // a value of D that holds a null
	}{
		{"property", `"type": "object", "properties": {"p": {"type": "string", "x-nullable": true}}`, `{"p": null}`},
		{"alias", `"type": "object", "properties": {"p": {"type": "string", "x-isnullable": true}}`, `{"p": null}`},
		{"required", `"type": "object", "required": ["p"], "properties": {"p": {"type": "string", "x-nullable": true}}`, `{"p": null}`},
		{"with enum", `"type": "object", "properties": {"p": {"type": "string", "x-nullable": true, "enum": ["a"]}}`, `{"p": null}`},
		{"with format", `"type": "object", "properties": {"p": {"type": "string", "format": "date", "x-nullable": true}}`, `{"p": null}`},
		{"with allOf", `"type": "object", "properties": {"p": {"x-nullable": true, "type": "string", "allOf": [{"$ref": "#/definitions/S"}]}}`, `{"p": null}`},
		{"nullable definition", `"type": "object", "properties": {"p": {"$ref": "#/definitions/N"}}`, `{"p": null}`},
		{"items", `"type": "array", "items": {"type": "integer", "x-nullable": true}`, `[1, null]`},
		{"additionalProperties", `"type": "object", "additionalProperties": {"type": "boolean", "x-nullable": true}`, `{"a": null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := loadEnumDoc(t, enumDoc(`{`+definitions+`,
				"D": {`+tc.schema+`, "default": `+tc.value+`, "example": `+tc.value+`, "enum": [`+tc.value+`]}}`))

			assert.Empty(t, nullFindings(doc))

			// JSON Schema draft 4 has a null type: the extensions do not apply
			assert.Len(t, nullFindings(doc, SwaggerSchema(false)), 3)
		})
	}

	t.Run("not nullable", func(t *testing.T) {
		doc := loadEnumDoc(t, enumDoc(`{"D": {"type": "object", "properties": {"p": {"type": "string", "x-nullable": false}},
			"default": {"p": null}, "example": {"p": null}, "enum": [{"p": null}]}}`))
		assert.Len(t, nullFindings(doc), 3)
	})
}

func TestNullValues_NullableSimpleItems(t *testing.T) {
	for _, extension := range []string{xNullable, xIsNullable} {
		t.Run(extension, func(t *testing.T) {
			doc := loadEnumDoc(t, nullItemsDoc(`{"type": "string", "enum": ["a"], "`+extension+`": true}`))
			res, _ := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
			assert.Empty(t, res.Errors)

			res, _ = NewSpecValidator(doc.Schema(), strfmt.Default, SwaggerSchema(false)).Validate(doc)
			assert.NotEmpty(t, res.Errors)
		})
	}
}

// The extensions apply to the values of a spec only.
func TestNullValues_OtherData(t *testing.T) {
	schema := new(spec.Schema).Typed("string", "")
	schema.AddExtension(xNullable, true)

	require.Error(t, AgainstSchema(schema, nil, strfmt.Default))
	require.Error(t, AgainstSchema(schema, nil, strfmt.Default, SwaggerSchema(true)))
}

// nullFindings returns the locations of the errors and warnings about a default, an example or an enum value.
func nullFindings(doc *loads.Document, options ...Option) []string {
	validator := NewSpecValidator(doc.Schema(), strfmt.Default, options...)
	validator.SetContinueOnErrors(true)
	res, _ := validator.Validate(doc)

	var found []string
	for _, located := range append(res.LocatedErrors(), res.LocatedWarnings()...) {
		for _, keyword := range []string{"/default", "/example", "/enum"} {
			if strings.HasPrefix(located.Pointer, "/definitions/D"+keyword) {
				found = append(found, located.Pointer)
			}
		}
	}
	slices.Sort(found)

	return slices.Compact(found)
}

func TestNullValues_Enum(t *testing.T) {
	for _, tc := range []struct {
		name    string
		schema  string
		data    any
		isValid bool
	}{
		{"null in enum", `{"enum": ["a", null]}`, nil, true},
		{"null in enum, null type", `{"type": ["string", "null"], "enum": ["a", null]}`, nil, true},
		{"other value", `{"enum": [null, "a"]}`, "a", true},
		{"null not in enum", `{"enum": ["a"]}`, nil, false},
		{"null in enum, rejected by the type", `{"type": "string", "enum": ["a", null]}`, nil, false},
		{"value not in enum", `{"enum": ["a", null]}`, "b", false},
		{"zero value not in enum", `{"enum": ["a", null]}`, "", false},
		{"nested", `{"properties": {"p": {"enum": ["a", null]}}}`, map[string]any{"p": nil}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := new(spec.Schema)
			require.NoError(t, json.Unmarshal([]byte(tc.schema), schema))

			err := AgainstSchema(schema, tc.data, strfmt.Default)
			if tc.isValid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}

	// the function called by generated code gives the same results
	require.Nil(t, Enum("p", "body", nil, []any{"a", nil}))
	require.NotNil(t, Enum("p", "body", nil, []any{"a"}))
}
