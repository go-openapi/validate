// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	stderrors "errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/errors"
	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// enumDoc wraps definitions into a document without any path.
func enumDoc(definitions string) string {
	return `{"swagger": "2.0", "info": {"title": "t", "version": "1"}, "paths": {}, "definitions": ` + definitions + `}`
}

// enumWarnings returns the message of each enum warning by location. It fails when two warnings share a location.
func enumWarnings(t *testing.T, doc *loads.Document, options ...Option) (map[string]string, *Result) {
	t.Helper()

	validator := NewSpecValidator(doc.Schema(), strfmt.Default, options...)
	validator.SetContinueOnErrors(true)
	res, _ := validator.Validate(doc)

	got := make(map[string]string)
	for _, warning := range res.LocatedWarnings() {
		message := warning.Err.Error()
		if !strings.HasPrefix(message, "enum value ") {
			continue
		}
		require.NotContains(t, got, warning.Pointer)
		got[warning.Pointer] = message
	}

	return got, res
}

func loadEnumDoc(t *testing.T, document string) *loads.Document {
	t.Helper()

	doc, err := loads.Analyzed(json.RawMessage(document), "")
	require.NoError(t, err)

	return doc
}

func TestValidateEnumValues_Locations(t *testing.T) {
	doc := loadEnumDoc(t, `{
  "swagger": "2.0", "info": {"title": "t", "version": "1"},
  "parameters": {"p": {"name": "p", "in": "query", "type": "integer", "enum": [1, "a"]}},
  "responses": {"r": {"description": "ok", "headers": {"X-A": {"type": "string", "format": "date", "enum": ["2026-12-31", "nope"]}}}},
  "paths": {"/a/{id}": {
    "parameters": [{"name": "id", "in": "path", "required": true, "type": "string", "maxLength": 1, "enum": ["a", "bc"]}],
    "get": {
      "operationId": "getA",
      "parameters": [
        {"name": "ids", "in": "query", "type": "array", "items": {"type": "integer", "enum": [1, null]}},
        {"name": "ok", "in": "query", "type": "string", "x-isnullable": true, "enum": ["a", null]},
        {"name": "all", "in": "query", "type": "array", "items": {"type": "string"}, "enum": [["a"], [1]]}
      ],
      "responses": {"200": {"description": "ok", "schema": {"type": "array", "items": {"$ref": "#/definitions/bad~0name"}}}}
    },
    "post": {
      "operationId": "postA",
      "parameters": [{"name": "body", "in": "body", "schema": {"$ref": "#/definitions/bad~0name"}}],
      "responses": {"200": {"description": "ok"}}
    }
  }},
  "definitions": {"bad~name": {"type": "object", "properties": {"a/b": {"type": "boolean", "enum": [true, "no"]}}}}
}`)

	got, res := enumWarnings(t, doc)
	assert.Empty(t, res.Errors)
	assert.Equal(t, map[string]string{
		"/parameters/p/enum/1": `enum value "a" in parameters.p does not validate its schema: ` +
			`parameters.p.enum.1 in body must be of type integer: "string"`,
		"/responses/r/headers/X-A/enum/1": `enum value "nope" in responses.r.headers.X-A does not validate its schema: ` +
			`responses.r.headers.X-A.enum.1 in body must be of type date: "nope"`,
		"/paths/~1a~1{id}/parameters/0/enum/1": `enum value "bc" in paths./a/{id}.parameters.0 does not validate its schema: ` +
			`paths./a/{id}.parameters.0.enum.1 in body should be at most 1 chars long`,
		"/paths/~1a~1{id}/get/parameters/0/items/enum/1": `enum value null in paths./a/{id}.get.parameters.0.items does not validate its schema: ` +
			`paths./a/{id}.get.parameters.0.items.enum.1 in body must be of type integer: "null"`,
		"/paths/~1a~1{id}/get/parameters/2/enum/1": `enum value [1] in paths./a/{id}.get.parameters.2 does not validate its schema: ` +
			`paths./a/{id}.get.parameters.2.enum.1.0 in body must be of type string: "number"`,
		"/definitions/bad~0name/properties/a~1b/enum/1": `enum value "no" in definitions.bad~name.properties.a/b does not validate its schema: ` +
			`definitions.bad~name.properties.a/b.enum.1 in body must be of type boolean: "string"`,
	}, got)
}

func TestValidateEnumValues_Schemas(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema string
		want   []string // the pointers below /definitions/D
	}{
		{"tuple", `{"type": "array", "items": [{"type": "string"}, {"type": "integer"}], "enum": [["a", 1], ["a", "b"]]}`, []string{"/enum/1"}},
		{"object", `{"type": "object", "properties": {"n": {"type": "integer"}}, "enum": [{"n": "a"}, {"n": 1}]}`, []string{"/enum/0"}},
		{"missing property", `{"type": "object", "required": ["n"], "properties": {"n": {"type": "integer"}}, "enum": [{}]}`, []string{"/enum/0"}},
		{"format of items", `{"type": "array", "items": {"type": "string", "format": "date-time"}, "enum": [["not-a-date"]]}`, []string{"/enum/0"}},
		{"length of items", `{"type": "array", "items": {"type": "string", "maxLength": 1}, "enum": [["abc"]]}`, []string{"/enum/0"}},
		{"enum of items", `{"type": "array", "items": {"type": "string", "enum": ["a"]}, "enum": [["a"], ["b"]]}`, []string{"/enum/1"}},
		{"items with $ref", `{"type": "array", "items": {"$ref": "#/definitions/S"}, "enum": [["a"], [1]]}`, []string{"/enum/1"}},
		{"allOf", `{"allOf": [{"$ref": "#/definitions/S"}], "enum": ["a", 1]}`, []string{"/enum/1"}},
		{"two values", `{"type": "string", "enum": [1, "a", 2]}`, []string{"/enum/0", "/enum/2"}},
		{
			"recursive", `{"type": "object", "properties": {"d": {"$ref": "#/definitions/D"}, "n": {"type": "integer"}},
			"enum": [{"n": 1}, {"d": {"n": 1}}, {"d": {"n": "a"}}]}`, []string{"/enum/2"},
		},
		{"null", `{"type": "string", "enum": ["a", null]}`, []string{"/enum/1"}},
		{"null, not nullable", `{"type": "string", "x-nullable": false, "enum": ["a", null]}`, []string{"/enum/1"}},
		{"null, nullable", `{"type": "string", "x-nullable": true, "enum": ["a", null]}`, nil},
		{"null, alias of nullable", `{"type": "string", "x-isnullable": true, "enum": ["a", null]}`, nil},
		{"integers as numbers", `{"type": "number", "enum": [1, 1.5]}`, nil},
		{"no type", `{"enum": ["a", 1, null]}`, nil},
		{"unknown format", `{"type": "string", "format": "nope", "enum": ["a"]}`, nil},
		{"value similar to a schema", `{"type": "object", "enum": [{"type": "array"}, {"items": "a"}]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, res := enumWarnings(t, loadEnumDoc(t, enumDoc(`{"S": {"type": "string"}, "D": `+tc.schema+`}`)))
			assert.Empty(t, res.Errors)

			var want []string // sortedKeys returns nil on an empty map
			for _, pointer := range tc.want {
				want = append(want, "/definitions/D"+pointer)
			}
			assert.Equal(t, want, sortedKeys(got))
		})
	}
}

func TestValidateEnumValues_NullableInJSONSchema(t *testing.T) {
	doc := loadEnumDoc(t, enumDoc(`{
		"Swagger": {"type": "string", "x-nullable": true, "enum": ["a", null]},
		"Alias": {"type": "string", "x-isnullable": true, "enum": ["a", null]},
		"JSONSchema": {"type": ["string", "null"], "enum": ["a", null]}
	}`))

	got, _ := enumWarnings(t, doc)
	assert.Empty(t, got)

	got, _ = enumWarnings(t, doc, SwaggerSchema(false))
	assert.Equal(t, []string{"/definitions/Alias/enum/1", "/definitions/Swagger/enum/1"}, sortedKeys(got))
}

// Validating a document with a $ref that does not resolve drops the broken parameters from the decoded operation.
// The enum of the last parameter must still be checked against its own type.
func TestValidateEnumValues_BrokenParameters(t *testing.T) {
	doc := loadEnumDoc(t, `{
  "swagger": "2.0", "info": {"title": "t", "version": "1"},
  "paths": {"/a": {"get": {
    "operationId": "getA",
    "parameters": [
      {"$ref": "#/parameters/nope"},
      {"name": "s", "in": "query", "type": "string", "enum": ["a"]},
      {"name": "n", "in": "query", "type": "integer", "enum": [1, "b"]}
    ],
    "responses": {"200": {"description": "ok"}}
  }}}
}`)

	got, res := enumWarnings(t, doc)
	assert.NotEmpty(t, res.Errors)
	assert.Equal(t, []string{"/paths/~1a/get/parameters/2/enum/1"}, sortedKeys(got))
}

// A caller needs the type, the value and the code of each reason to handle these warnings on its own terms.
func TestValidateEnumValues_InvalidEnumValue(t *testing.T) {
	doc := loadEnumDoc(t, enumDoc(`{
		"Long": {"type": "string", "maxLength": 1, "enum": ["a", "bc"]},
		"Pair": {"type": "array", "items": {"type": "integer"}, "enum": [["x", "y"]]}
	}`))
	res, warnings := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)

	type finding struct {
		value any
		codes []int32
	}
	want := map[string]finding{
		"/definitions/Long/enum/1": {value: "bc", codes: []int32{errors.TooLongFailCode}},
		"/definitions/Pair/enum/0": {value: []any{"x", "y"}, codes: []int32{errors.InvalidTypeCode, errors.InvalidTypeCode}},
	}

	for name, located := range map[string][]Located{
		"warnings of the first result": res.LocatedWarnings(),
		"errors of the second result":  warnings.LocatedErrors(),
	} {
		t.Run(name, func(t *testing.T) {
			got := make(map[string]finding)
			for _, warning := range located {
				var invalid *InvalidEnumValue
				if !stderrors.As(warning.Err, &invalid) {
					continue
				}

				found := finding{value: invalid.Value}
				for _, reason := range invalid.Reasons {
					var coded errors.Error
					require.TrueT(t, stderrors.As(reason, &coded))
					found.codes = append(found.codes, coded.Code())
				}
				got[warning.Pointer] = found

				rendered, err := json.Marshal(invalid)
				require.NoError(t, err)
				message, err := json.Marshal(invalid.Error())
				require.NoError(t, err)
				assert.JSONEqT(t, `{"code": 422, "message": `+string(message)+`}`, string(rendered))
			}
			assert.Equal(t, want, got)
		})
	}
}

// A relative $ref is resolved from the directory of the spec. A schema with a $ref that can't be loaded is skipped.
func TestValidateEnumValues_RemoteRef(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "models.json"),
		[]byte(`{"definitions": {"Remote": {"type": "string"}}}`), 0o600))
	specFile := filepath.Join(dir, "swagger.json")
	require.NoError(t, os.WriteFile(specFile, []byte(enumDoc(`{
		"D": {"type": "array", "items": {"$ref": "models.json#/definitions/Remote"}, "enum": [["a"], [1]]},
		"E": {"type": "array", "items": {"$ref": "missing.json#/definitions/Remote"}, "enum": [[1]]}
	}`)), 0o600))

	doc, err := loads.Spec(specFile)
	require.NoError(t, err)

	got, _ := enumWarnings(t, doc)
	assert.Equal(t, map[string]string{
		"/definitions/D/enum/1": `enum value [1] in definitions.D does not validate its schema: ` +
			`definitions.D.enum.1.0 in body must be of type string: "number"`,
	}, got)
}
