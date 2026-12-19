// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// TestNestedValues_RepeatedNames checks that an invalid default or example is reported
// when the names leading to it repeat, as in /definitions/M/properties/a/properties/a.
func TestNestedValues_RepeatedNames(t *testing.T) {
	t.Parallel()

	const bad = `{"type":"integer","%s":"notint"}`

	for _, shape := range []struct {
		name   string
		schema string
		at     string
	}{
		{
			name:   "distinct properties",
			schema: `{"properties":{"a":{"properties":{"b":` + bad + `}}}}`,
			at:     "/properties/a/properties/b",
		},
		{
			name:   "same property",
			schema: `{"properties":{"a":{"properties":{"a":` + bad + `}}}}`,
			at:     "/properties/a/properties/a",
		},
		{
			name:   "below the same property",
			schema: `{"properties":{"a":{"properties":{"a":{"properties":{"b":` + bad + `}}}}}}`,
			at:     "/properties/a/properties/a/properties/b",
		},
		{
			name:   "items of items",
			schema: `{"type":"array","items":{"type":"array","items":` + bad + `}}`,
			at:     "/items/items",
		},
		{
			name:   "allOf in allOf",
			schema: `{"allOf":[{"allOf":[` + bad + `]}]}`,
			at:     "/allOf/0/allOf/0",
		},
		{
			name:   "additionalProperties of additionalProperties",
			schema: `{"additionalProperties":{"additionalProperties":` + bad + `}}`,
			at:     "/additionalProperties/additionalProperties",
		},
	} {
		t.Run(shape.name, func(t *testing.T) {
			t.Parallel()

			t.Run("default", func(t *testing.T) {
				errs, _ := validateDefinitions(t, `{"M":`+fmt.Sprintf(shape.schema, jsonDefault)+`}`)
				assert.Equal(t, []string{"/definitions/M" + shape.at + "/default"}, errs.errorLocations)
			})

			t.Run("example", func(t *testing.T) {
				errs, warnings := validateDefinitions(t, `{"M":`+fmt.Sprintf(shape.schema, swaggerExample)+`}`)
				assert.Empty(t, errs.Errors)
				assert.Contains(t, warnings.errorLocations, "/definitions/M"+shape.at+"/example")
			})
		})
	}
}

// TestNestedValues_RecursiveDefinition checks that validating the default and the example of
// a recursive definition ends, and reports each invalid value once per place it is declared.
//
// Validating a value expands the $ref of its schema in place. The walk must not enter
// what that expansion adds.
func TestNestedValues_RecursiveDefinition(t *testing.T) {
	t.Parallel()

	const references = 10
	holders := make([]string, 0, references)
	for i := range references {
		holders = append(holders, fmt.Sprintf(`"p%d":{"$ref":"#/definitions/Node"}`, i))
	}

	for _, keyword := range []string{jsonDefault, swaggerExample} {
		t.Run(keyword, func(t *testing.T) {
			t.Parallel()

			errs, warnings := validateDefinitions(t, `{
				"Holder":{"type":"object","properties":{`+strings.Join(holders, ",")+`}},
				"Node":{
					"type":"object",
					"`+keyword+`":{"v":1},
					"properties":{
						"v":{"type":"string"},
						"left":{"$ref":"#/definitions/Node"},
						"right":{"type":"array","items":{"$ref":"#/definitions/Node"}}
					}
				}
			}`)

			found := errs
			if keyword == swaggerExample {
				assert.Empty(t, errs.Errors)
				found = warnings
			}

			located := 0
			for _, at := range found.errorLocations {
				if strings.HasPrefix(at, "/definitions/Node/") {
					located++
					assert.EqualT(t, "/definitions/Node/"+keyword+"/v", at)
				}
			}
			assert.EqualT(t, 1, located)
		})
	}
}

func validateDefinitions(t *testing.T, definitions string) (errs, warnings *Result) {
	t.Helper()

	doc, err := loads.Analyzed(json.RawMessage(`{
		"swagger":"2.0",
		"info":{"title":"t","version":"1"},
		"paths":{},
		"definitions":`+definitions+`
	}`), "")
	require.NoError(t, err)

	return NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
}

// TestNestedValues_UnnamedParameter checks that an invalid default or example is reported
// inside the schema of a parameter without a name.
//
// No pointer can be worked out for such a parameter: everything below it is located
// on the array of parameters.
func TestNestedValues_UnnamedParameter(t *testing.T) {
	t.Parallel()

	for _, keyword := range []string{jsonDefault, swaggerExample} {
		t.Run(keyword, func(t *testing.T) {
			t.Parallel()

			doc, err := loads.Analyzed(json.RawMessage(`{
				"swagger":"2.0",
				"info":{"title":"t","version":"1"},
				"paths":{"/a":{"post":{
					"parameters":[{"in":"body","schema":{"properties":{"a":{"type":"integer","`+keyword+`":"notint"}}}}],
					"responses":{"200":{"description":"ok"}}
				}}}
			}`), "")
			require.NoError(t, err)

			validator := NewSpecValidator(doc.Schema(), strfmt.Default)
			validator.SetContinueOnErrors(true)
			errs, warnings := validator.Validate(doc)

			found := errs
			if keyword == swaggerExample {
				found = warnings
			}
			assert.True(t, hasMessageContaining(found.Errors, ".a."+keyword+" in body must be of type integer"),
				"got: %v", found.Errors)
		})
	}
}
