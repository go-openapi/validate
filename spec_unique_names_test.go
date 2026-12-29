// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
)

// uniqueNamesDoc returns a spec with the path /i, made of members, and of the top-level members others.
func uniqueNamesDoc(members, others string) string {
	return fmt.Sprintf(`{"swagger": "2.0", "info": {"title": "t", "version": "1"}, "produces": ["application/json"],
		%s "paths": {"/i": {%s}}}`, others, members)
}

func TestValidateUniqueNames(t *testing.T) {
	t.Parallel()

	const (
		upper       = `{"name": "X-Request-Id", "in": "header", "type": "string"}`
		lower       = `{"name": "x-request-id", "in": "header", "type": "integer"}`
		underscore  = `{"name": "X_Request_Id", "in": "header", "type": "string"}`
		queryUpper  = `{"name": "ID", "in": "query", "type": "string"}`
		queryLower  = `{"name": "id", "in": "query", "type": "integer"}`
		queryLower2 = `{"name": "id", "in": "query", "type": "string"}`
		headerID    = `{"name": "id", "in": "header", "type": "string"}`
		ok          = `"responses": {"200": {"description": "ok"}}`
		sameHeader  = `, which are the same header: header names are not case-sensitive`
		shared      = `"parameters": {"up": ` + upper + `, "low": ` + lower + `},`
		refs        = `{"$ref": "#/parameters/up"}, {"$ref": "#/parameters/low"}`
		rates       = `{"description": "ok", "headers": {"X-Rate": {"type": "string"}, "x-rate": {"type": "integer"}}}`
	)
	get := func(params string) string {
		return `"get": {"operationId": "getI", "parameters": [` + params + `], ` + ok + `}`
	}
	pathItem := func(params, operation string) string {
		return `"parameters": [` + params + `], ` + operation
	}

	for _, tc := range []struct {
		name     string
		doc      string
		expected resolvedPointers // pointer by message
	}{
		{
			name: "headers of an operation differ by case",
			doc:  uniqueNamesDoc(get(upper+","+lower), ""),
			expected: resolvedPointers{
				`operation "getI" declares "X-Request-Id" and "x-request-id"` + sameHeader: "/paths/~1i/get/parameters/1",
			},
		},
		{
			name: "headers of an operation given by $ref differ by case",
			doc:  uniqueNamesDoc(get(refs), shared),
			expected: resolvedPointers{
				`operation "getI" declares "X-Request-Id" and "x-request-id"` + sameHeader: "/paths/~1i/get/parameters/1",
			},
		},
		{
			name: "headers of a path item differ by case",
			doc:  uniqueNamesDoc(pathItem(upper+","+lower, get("")), ""),
			expected: resolvedPointers{
				`path "/i" declares "X-Request-Id" and "x-request-id"` + sameHeader: "/paths/~1i/parameters/1",
			},
		},
		{
			name: "headers of a path item given by $ref differ by case",
			doc:  uniqueNamesDoc(pathItem(refs, get("")), shared),
			expected: resolvedPointers{
				`path "/i" declares "X-Request-Id" and "x-request-id"` + sameHeader: "/paths/~1i/parameters/1",
			},
		},
		{
			name: "a path item declares a parameter twice",
			doc:  uniqueNamesDoc(pathItem(queryLower+","+queryLower2, get("")), ""),
			expected: resolvedPointers{
				`duplicate parameter name "id" for "query" in path "/i"`: "/paths/~1i/parameters/1",
			},
		},
		{
			name: "an operation overrides the parameters of its path item",
			doc:  uniqueNamesDoc(pathItem(upper+","+queryLower, get(lower+","+queryLower2)), ""),
		},
		{
			name: "distinct parameters",
			doc:  uniqueNamesDoc(get(strings.Join([]string{upper, underscore, queryUpper, queryLower, headerID}, ",")), ""),
		},
		{
			name: "headers of a response differ by case",
			doc: uniqueNamesDoc(
				`"get": {"operationId": "getI", "responses": {"200": `+rates+`, "default": `+rates+`}}`, ""),
			expected: resolvedPointers{
				`response 200 of operation "getI" declares "X-Rate" and "x-rate"` + sameHeader:     "/paths/~1i/get/responses/200/headers/x-rate",
				`response default of operation "getI" declares "X-Rate" and "x-rate"` + sameHeader: "/paths/~1i/get/responses/default/headers/x-rate",
			},
		},
		{
			name: "headers of a shared response differ by case",
			doc: uniqueNamesDoc(
				`"get": {"operationId": "getI", "responses": {"200": {"$ref": "#/responses/rates"}}},
				 "put": {"operationId": "putI", "responses": {"200": {"$ref": "#/responses/rates"}}}`,
				`"responses": {"rates": `+rates+`},`),
			expected: resolvedPointers{
				`response "rates" declares "X-Rate" and "x-rate"` + sameHeader: "/responses/rates/headers/x-rate",
			},
		},
		{
			name: "the same header in two responses",
			doc: uniqueNamesDoc(`"get": {"operationId": "getI", "responses": {
				"200": {"description": "ok", "headers": {"X-Rate": {"type": "string"}}},
				"default": {"description": "ko", "headers": {"x-rate": {"type": "string"}}}}}`, ""),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			actual := locatedFindings(t, tc.doc)
			if tc.expected == nil {
				assert.Empty(t, actual)

				return
			}
			assert.Equal(t, tc.expected, actual)
		})
	}
}
