// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func TestAdditionalItems(t *testing.T) {
	const strings = `"additionalItems": {"type": "string"}`

	for _, tc := range []struct {
		name     string
		schema   string
		data     string
		rejected []string
	}{
		{"all valid", `{"items": [{}, {}], ` + strings + `}`, `[1, 1, "a", "a", "a"]`, nil},
		{"every item is checked", `{"items": [{}, {}], ` + strings + `}`, `[1, 1, 2, "a", 3]`, []string{"/2", "/4"}},
		{"long tuple", `{"items": [{}, {}, {}], ` + strings + `}`, `[1, 1, 1, 2]`, []string{"/3"}},
		{"no additional item", `{"items": [{}, {}], ` + strings + `}`, `[1, 1]`, nil},
		{"not allowed", `{"items": [{}], "additionalItems": false}`, `[1, 2]`, []string{""}},
		{"ignored without items", `{` + strings + `}`, `[1, 2]`, nil},
		{"ignored with a single schema", `{"items": {"type": "integer"}, ` + strings + `}`, `[1, 2]`, nil},
		{"false ignored with a single schema", `{"items": {"type": "integer"}, "additionalItems": false}`, `[1, 2]`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := new(spec.Schema)
			require.NoError(t, json.Unmarshal([]byte(tc.schema), schema))
			var data any
			require.NoError(t, json.Unmarshal([]byte(tc.data), &data))

			located := NewSchemaValidator(schema, nil, "", strfmt.Default).Validate(data).LocatedErrors()
			require.Len(t, located, len(tc.rejected))
			for i, rejected := range tc.rejected {
				assert.Equal(t, rejected, located[i].Pointer)
			}
		})
	}
}
