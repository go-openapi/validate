// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func TestValidateUnknownFormats(t *testing.T) {
	doc, err := loads.Analyzed(json.RawMessage(unknownFormatsDoc), "")
	require.NoError(t, err)

	validator := NewSpecValidator(doc.Schema(), numberFormats(t))
	errs, _ := validator.Validate(doc)
	assert.Empty(t, errs.Errors)

	got := make(map[string]string)
	for _, warning := range errs.LocatedWarnings() {
		if message := warning.Err.Error(); strings.HasSuffix(message, "values are not checked against it") {
			got[warning.Pointer] = message
		}
	}

	message := func(format, in, typ string) string { return unknownFormatMsg(format, in, typ).Error() }
	assert.Equal(t, map[string]string{
		"/parameters/p/format":                             message("nope", "parameters.p", "string"),
		"/responses/r/headers/X-A/format":                  message("nope", "responses.r.headers.X-A", "integer"),
		"/paths/~1a/parameters/0/format":                   message("huge-int", "paths./a.parameters.0", "number"),
		"/paths/~1a/get/parameters/0/items/items/format":   message("duration", "paths./a.get.parameters.0.items.items", "integer"),
		"/paths/~1a/get/responses/200/headers/X-B/format":  message("nope", "paths./a.get.responses.200.headers.X-B", "string"),
		"/paths/~1a/get/responses/200/schema/items/format": message("nope", "paths./a.get.responses.200.schema.items", "string"),
		"/definitions/bad/properties/a/format":             message("int64", "definitions.bad.properties.a", "string"),
	}, got)
}
