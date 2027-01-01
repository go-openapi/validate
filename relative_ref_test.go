// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/swag/loading"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// remoteModels has a $ref to itself, a $ref to another file and a $ref back to the spec.
const remoteModels = `{"definitions": {
	"Short": {"type": "string", "maxLength": 3},
	"Local": {"type": "object", "properties": {"s": {"$ref": "#/definitions/Short"}}},
	"Node": {"type": "object", "properties": {"s": {"$ref": "#/definitions/Short"}, "next": {"$ref": "#/definitions/Node"}}},
	"Sibling": {"type": "object", "properties": {"n": {"$ref": "other.json#/definitions/Number"}}},
	"Back": {"type": "object", "properties": {"b": {"$ref": "../spec.json#/definitions/Flag"}}}
}}`

const remoteOther = `{"definitions": {"Number": {"type": "integer"}}}`

// writeSpecFiles writes a spec and the files it refers to, out of the current directory.
func writeSpecFiles(t *testing.T, document string) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "models"), 0o700))
	for name, content := range map[string]string{
		"spec.json":          document,
		"models/models.json": remoteModels,
		"models/other.json":  remoteOther,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), 0o600))
	}

	return filepath.Join(dir, "spec.json")
}

// valuesDoc declares a definition D with the same value as a default, an example and an enum.
func valuesDoc(schema, value string) string {
	return enumDoc(`{"Flag": {"type": "boolean"}, "Indirect": {"$ref": "models/models.json#/definitions/Short"},
		"D": {` + schema + `, "default": ` + value + `, "example": ` + value + `, "enum": [` + value + `]}}`)
}

func TestValues_RelativeRef(t *testing.T) {
	property := func(ref string) string {
		return `"type": "object", "properties": {"p": {"$ref": "` + ref + `"}}`
	}

	for _, tc := range []struct {
		name    string
		schema  string
		valid   string
		invalid string
	}{
		{"items", `"type": "array", "items": {"$ref": "models/models.json#/definitions/Short"}`, `["a"]`, `["abcd"]`},
		{"property", property("models/models.json#/definitions/Short"), `{"p": "a"}`, `{"p": "abcd"}`},
		{"allOf", `"allOf": [{"$ref": "models/models.json#/definitions/Local"}]`, `{"s": "a"}`, `{"s": "abcd"}`},
		{"through a local $ref", property("#/definitions/Indirect"), `{"p": "a"}`, `{"p": "abcd"}`},
		{"to the same file", property("models/models.json#/definitions/Local"), `{"p": {"s": "a"}}`, `{"p": {"s": "abcd"}}`},
		{"to another file", property("models/models.json#/definitions/Sibling"), `{"p": {"n": 1}}`, `{"p": {"n": "a"}}`},
		{"back to the spec", property("models/models.json#/definitions/Back"), `{"p": {"b": true}}`, `{"p": {"b": 1}}`},
		{
			"circular", property("models/models.json#/definitions/Node"),
			`{"p": {"next": {"next": {"next": {"s": "a"}}}}}`, `{"p": {"next": {"next": {"next": {"s": "abcd"}}}}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := loads.Spec(writeSpecFiles(t, valuesDoc(tc.schema, tc.valid)))
			require.NoError(t, err)
			res, _ := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
			assert.Empty(t, res.Errors)
			assert.Empty(t, valueFindings(doc))

			doc, err = loads.Spec(writeSpecFiles(t, valuesDoc(tc.schema, tc.invalid)))
			require.NoError(t, err)
			found := strings.Join(valueFindings(doc)["D"], " ")
			for _, keyword := range []string{"/default", "/example", "/enum/0"} {
				assert.Contains(t, found, "/definitions/D"+keyword)
			}
			res, _ = NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
			for _, found := range append(res.Errors, res.Warnings...) {
				assert.NotContains(t, found.Error(), invalidSchemaProvidedPrefix)
			}
		})
	}
}

// A $ref to the spec leads to the document in memory, not to the file.
func TestValues_RelativeRef_ModifiedSpec(t *testing.T) {
	doc, err := loads.Spec(writeSpecFiles(t, valuesDoc(
		`"type": "object", "properties": {"p": {"$ref": "#/definitions/Flag"}}`, `{"p": 1}`)))
	require.NoError(t, err)
	require.Len(t, valueFindings(doc)["D"], 3)

	flag := doc.Spec().Definitions["Flag"]
	flag.Type = []string{"integer"}
	doc.Spec().Definitions["Flag"] = flag
	assert.Empty(t, valueFindings(doc))
}

func TestValues_RelativeRef_HTTP(t *testing.T) {
	spec := writeSpecFiles(t, valuesDoc(`"type": "array", "items": {"$ref": "models/models.json#/definitions/Node"}`, `[{"s": "a"}]`))
	server := httptest.NewServer(http.FileServer(http.Dir(filepath.Dir(spec))))
	defer server.Close()

	doc, err := loads.Spec(server.URL + "/spec.json")
	require.NoError(t, err)
	assert.Empty(t, valueFindings(doc))
}

// A $ref to the spec resolves against the document in memory: the file is not read again.
func TestSpecValidator_LoadsSpecOnce(t *testing.T) {
	doc, err := loads.Spec(writeSpecFiles(t, `{
  "swagger": "2.0", "info": {"title": "t", "version": "1"},
  "definitions": {"Node": {"type": "object", "properties": {"next": {"$ref": "#/definitions/Node"}}, "default": {"next": {}}}},
  "paths": {"/a": {"post": {
    "operationId": "postA",
    "parameters": [{"name": "b", "in": "body", "schema": {"$ref": "#/definitions/Node"}}],
    "responses": {"200": {"description": "ok", "schema": {"$ref": "#/definitions/Node"}}}
  }}}
}`))
	require.NoError(t, err)

	var loaded []string
	loader := func(path string, options ...loading.Option) (json.RawMessage, error) {
		loaded = append(loaded, path)

		return loading.LoadFromFileOrHTTP(path, options...)
	}
	res, _ := NewSpecValidator(doc.Schema(), strfmt.Default, WithPathLoader(loader)).Validate(doc)
	assert.Empty(t, res.Errors)
	assert.Empty(t, loaded)
}
