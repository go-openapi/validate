// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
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
