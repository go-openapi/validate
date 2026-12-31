// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"testing"

	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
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
