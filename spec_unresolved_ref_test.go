// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// An error about a $ref names the first key that the document does not hold.
func TestSpec_UnresolvedRefNamesMissingKey(t *testing.T) {
	t.Parallel()

	const (
		someRefs = "some references could not be resolved in spec. First found: "
		ok       = `"responses": {"200": {"description": "OK"}}`
	)

	for _, tc := range []struct {
		name, operation, sections string
		want                      []string
	}{
		{
			"response, no section", `"responses": {"200": {"$ref": "#/responses/missing"}}`, ``,
			[]string{
				someRefs + `object has no key "responses": JSON pointer error`,
				`could not resolve reference in /a to $ref #/responses/missing: object has no key "responses": JSON pointer error`,
			},
		},
		{
			"response, in a section", `"responses": {"200": {"$ref": "#/responses/missing"}}`, `, "responses": {"other": {"description": "OK"}}`,
			[]string{
				someRefs + `object has no key "missing": JSON pointer error`,
				`could not resolve reference in /a to $ref #/responses/missing: object has no key "missing": JSON pointer error`,
			},
		},
		{
			"parameter, no section", `"parameters": [{"$ref": "#/parameters/missing"}], ` + ok, ``,
			[]string{
				someRefs + `object has no key "parameters": JSON pointer error`,
				`could not resolve reference in "/a".GET to $ref #/parameters/missing: object has no key "parameters": JSON pointer error`,
			},
		},
		{
			"allOf, no properties", ok,
			`, "definitions": {"A": {"allOf": [{"$ref": "#/definitions/B/properties/missing"}]}, "B": {"type": "object"}}`,
			[]string{
				someRefs + `object has no key "properties": JSON pointer error`,
				`could not resolve reference in A to $ref #/definitions/B/properties/missing: object has no key "properties": JSON pointer error`,
			},
		},
		{
			"schema of a parameter, no section",
			`"parameters": [{"name": "b", "in": "body", "schema": {"type": "array", "items": {"$ref": "#/definitions/missing"}}}], ` + ok, ``,
			[]string{
				someRefs + `object has no key "definitions": JSON pointer error`,
				`could not resolve reference in "/a".GET to $ref #/definitions/missing: object has no key "definitions": JSON pointer error`,
			},
		},
		{
			"schema of a response, in a section",
			`"responses": {"200": {"description": "OK", "schema": {"$ref": "#/definitions/missing"}}}`, `, "definitions": {"A": {"type": "object"}}`,
			[]string{
				someRefs + `object has no key "missing": JSON pointer error`,
				`could not resolve reference in /a to $ref #/definitions/missing: object has no key "missing": JSON pointer error`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc, err := loads.Analyzed(json.RawMessage(`{"swagger": "2.0", "info": {"title": "t", "version": "1"},
				"paths": {"/a": {"get": {`+tc.operation+`}}}`+tc.sections+`}`), "")
			require.NoError(t, err)

			validator := NewSpecValidator(doc.Schema(), strfmt.Default)
			validator.SetContinueOnErrors(true)
			res, _ := validator.Validate(doc)

			got := errorMessages(res)
			for _, want := range tc.want {
				assert.Contains(t, got, want)
			}
			for _, message := range got {
				assert.StringNotContainsT(t, message, "nil value")
			}
		})
	}
}

// The $ref that fails is in another file, or leads to a missing file.
func TestSpec_UnresolvedRefInAnotherFile(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, ref, want string }{
		{"missing file", "missing.json#/definitions/A", `to $ref missing.json#/definitions/A: cannot load spec: `},
		{
			"missing key in another file", "remote.json#/definitions/Broken",
			`to $ref #/definitions/missing: object has no key "missing": JSON pointer error`,
		},
		{
			"missing section in another file", "nosection.json#/Broken",
			`to $ref #/definitions/missing: object has no key "definitions": JSON pointer error`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			specPath := filepath.Join(dir, "spec.json")
			for name, content := range map[string]string{
				"spec.json": `{"swagger": "2.0", "info": {"title": "t", "version": "1"}, "paths": {"/a": {"get": {
					"responses": {"200": {"description": "OK", "schema": {"$ref": "` + tc.ref + `"}}}}}}}`,
				"remote.json":    `{"definitions": {"Broken": {"properties": {"p": {"$ref": "#/definitions/missing"}}}}}`,
				"nosection.json": `{"Broken": {"properties": {"p": {"$ref": "#/definitions/missing"}}}}`,
			} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
			}

			doc, err := loads.Spec(specPath)
			require.NoError(t, err)
			validator := NewSpecValidator(doc.Schema(), strfmt.Default)
			validator.SetContinueOnErrors(true)
			res, _ := validator.Validate(doc)
			assert.Contains(t, strings.Join(errorMessages(res), "\n"), "could not resolve reference in /a "+tc.want)
		})
	}
}
