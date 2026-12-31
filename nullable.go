// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"github.com/go-openapi/spec"
)

const (
	xNullable   = "x-nullable"
	xIsNullable = "x-isnullable" // alias of x-nullable, supported by go-swagger
)

// isSwagger returns true when the two rules set by [SwaggerSchema] are enabled.
func (svo *SchemaValidatorOptions) isSwagger() bool {
	return svo.EnableObjectArrayTypeCheck && svo.EnableArrayMustHaveItemsCheck
}

// acceptsNull returns true if a schema or items with these extensions accepts a null, whatever its type and enum.
//
// Swagger 2.0 has no null type: x-nullable and x-isnullable replace it. Only the values found in a spec
// (defaults, examples and enums) are checked this way: other data still needs the null type.
func (svo *SchemaValidatorOptions) acceptsNull(extensions spec.Extensions) bool {
	if !svo.nullableExtensions {
		return false
	}

	isNullable, _ := extensions.GetBool(xNullable)
	isAliasNullable, _ := extensions.GetBool(xIsNullable)

	return isNullable || isAliasNullable
}
