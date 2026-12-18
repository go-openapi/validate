// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
)

// Validator for string formats.
func TestFormatValidator_EdgeCases(t *testing.T) {
	// Apply
	v := newFormatValidator(
		rootPath(), "", "", strfmt.Default, nil,
	)
	v.setPath(newPathSegments("a", "b", "c"))

	// formatValidator applies to: Items, Parameter,Schema

	p := spec.Parameter{}
	p.Typed(stringType, "email")
	s := spec.Schema{}
	s.Typed(stringType, "uuid")
	i := spec.Items{}
	i.Typed(stringType, "datetime")

	sources := []any{&p, &s, &i}

	for _, source := range sources {
		// Default formats for strings
		assert.TrueT(t, v.Applies(source, reflect.String))
		// Do not apply for number formats
		assert.FalseT(t, v.Applies(source, reflect.Int))
	}

	assert.FalseT(t, v.Applies("A string", reflect.String))
	assert.FalseT(t, v.Applies(nil, reflect.String))
}

func TestStringValidation(t *testing.T) {
	type testParams struct {
		format string
		obj    fmt.Stringer
	}

	testCases := []*testParams{
		{
			format: "datetime",
			obj:    strfmt.NewDateTime(),
		},
		{
			format: "uuid",
			obj:    strfmt.UUID("00000000-0000-0000-0000-000000000000"),
		},
		{
			format: "email",
			obj:    strfmt.Email("name@domain.tld"),
		},
		{
			format: "bsonobjectid",
			obj:    strfmt.NewObjectId("60a7903427a1e6666d2b998c"),
		},
	}

	for _, v := range testCases {
		err := FormatOf(testID, "body", v.format, v.obj.String(), strfmt.Default)
		assert.Nil(t, err)
	}
}
