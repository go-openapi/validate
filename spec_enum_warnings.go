// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"slices"
	"strings"

	"github.com/go-openapi/errors"
	"github.com/go-openapi/jsonpointer"
	"github.com/go-openapi/spec"
)

const (
	swaggerEnum   = "enum"
	xNullable     = "x-nullable"
	xIsNullable   = "x-isnullable" // alias of x-nullable, supported by go-swagger
	reasonsJoiner = "; "
)

// simpleTypeKeywords lists the keywords of parameters, headers and items that constrain a value.
//
// They mean the same in a schema. Other keywords do not, e.g. required holds a boolean in a parameter.
var simpleTypeKeywords = []string{ //nolint:gochecknoglobals // private constant list
	"type", "format", "items", xNullable, xIsNullable,
	"maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum", "multipleOf",
	"maxLength", "minLength", "pattern",
	"maxItems", "minItems", "uniqueItems",
}

// InvalidEnumValue is the warning returned for an enum value rejected by the schema that declares it.
//
// Find it with [errors.As] in the results of [SpecValidator.Validate], to tell this warning from the others.
// [Result.LocatedWarnings] gives the location of the value, which ends with "/enum/" and the index of the value.
type InvalidEnumValue struct { //nolint:errname // returned as a warning, never as an error
	// Value is the enum value, as decoded from the spec. Numbers are float64.
	Value any

	// Reasons holds the errors found when validating Value. It is never empty.
	//
	// Most are [*errors.Validation], with a code for the constraint that failed, e.g. [errors.InvalidTypeCode].
	Reasons []error

	message string
}

func newInvalidEnumValue(value any, in string, reasons []error) *InvalidEnumValue {
	rendered, err := json.Marshal(value)
	if err != nil {
		rendered = fmt.Append(nil, value)
	}

	messages := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		messages = append(messages, reason.Error())
	}

	return &InvalidEnumValue{
		Value:   value,
		Reasons: reasons,
		message: fmt.Sprintf(InvalidEnumValueWarning, rendered, in, strings.Join(messages, reasonsJoiner)),
	}
}

// Error returns the message of the warning, with the message of each reason.
func (e *InvalidEnumValue) Error() string {
	return e.message
}

// Code returns [errors.CompositeErrorCode], like the other warnings about a spec.
func (e *InvalidEnumValue) Code() int32 {
	return errors.CompositeErrorCode
}

// Unwrap returns the reasons.
func (e *InvalidEnumValue) Unwrap() []error {
	return e.Reasons
}

// MarshalJSON renders the code and the message, like the errors built by [errors.New].
func (e *InvalidEnumValue) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"code":    e.Code(),
		"message": e.message,
	})
}

// validateEnumValues emits a warning (never an error) for each enum value rejected by the schema that declares it.
//
// JSON Schema allows such a value, so the spec remains valid, but no data can ever match it.
//
// It checks parameters, headers, their items and schemas, as indexed by [analysis.Spec.AllEnums].
// Each enum is checked once, where the document declares it, however many $ref lead to it.
//
// A null is accepted next to "x-nullable: true" or its alias "x-isnullable: true",
// when the swagger rules are enabled (see [SwaggerSchema]).
// JSON Schema draft 4 has a null type for this purpose.
func (s *SpecValidator) validateEnumValues(opts *SchemaValidatorOptions) *Result {
	res := validatorPools.results.Borrow()
	// opts never enables the swagger rules, because it applies to values: read them from the options of the spec
	isSwagger := s.schemaOptions.EnableObjectArrayTypeCheck && s.schemaOptions.EnableArrayMustHaveItemsCheck

	enums := s.analyzer.AllEnums()
	simpleTypes := s.simpleTypeEnums()
	for _, pointer := range sortedKeys(enums) {
		_, isSimple := simpleTypes[pointer]
		schema := s.declaredSchema(pointer, isSimple)
		if schema == nil {
			continue
		}

		isNullable := isSwagger && hasNullableExtension(schema.Extensions)
		at := localRefPath(pointer)
		for i, value := range enums[pointer] {
			if value == nil && isNullable {
				continue
			}

			valueAt := at.child(swaggerEnum).item(i)
			if reasons := s.enumValueMismatch(schema, valueAt, value, opts); len(reasons) > 0 {
				res.addWarningsAt(valueAt, newInvalidEnumValue(value, at.dotted(), reasons))
			}
		}
	}

	return res
}

// hasNullableExtension returns true if x-nullable or x-isnullable is true.
func hasNullableExtension(extensions spec.Extensions) bool {
	isNullable, _ := extensions.GetBool(xNullable)
	isAliasNullable, _ := extensions.GetBool(xIsNullable)

	return isNullable || isAliasNullable
}

// simpleTypeEnums returns the locations of the enums declared by parameters, headers and their items.
func (s *SpecValidator) simpleTypeEnums() map[string]struct{} {
	locations := make(map[string]struct{})
	for _, enums := range []map[string][]any{
		s.analyzer.ParameterEnums(), s.analyzer.HeaderEnums(), s.analyzer.ItemsEnums(),
	} {
		for pointer := range enums {
			locations[pointer] = struct{}{}
		}
	}

	return locations
}

// declaredSchema decodes the schema, parameter, header or items found at a location, without its enum.
//
// A value always matches its own enum, and comparing each value with all the others takes quadratic time.
//
// It reads the document as authored. The parameters of the decoded [spec.Swagger] can't be trusted here:
// when a $ref does not resolve, paramHelper.safeExpandedParamsFor drops the parameters it can't expand,
// and the indexes of the others change.
//
// It returns nil when the location holds nothing that decodes as a schema. The meta-schema reports this document.
func (s *SpecValidator) declaredSchema(location string, isSimple bool) *spec.Schema {
	pointer, err := jsonpointer.New(strings.TrimPrefix(location, "#"))
	if err != nil {
		return nil
	}

	node, _, err := pointer.Get(s.document)
	if err != nil {
		return nil
	}

	declared, isObject := node.(map[string]any)
	if !isObject {
		return nil
	}

	keywords := make(map[string]any, len(declared))
	if isSimple {
		for _, keyword := range simpleTypeKeywords {
			if value, isDeclared := declared[keyword]; isDeclared {
				keywords[keyword] = value
			}
		}
	} else {
		for keyword, value := range declared {
			if keyword != swaggerEnum {
				keywords[keyword] = value
			}
		}
	}

	raw, err := json.Marshal(keywords)
	if err != nil {
		return nil
	}

	schema := new(spec.Schema)
	if err := json.Unmarshal(raw, schema); err != nil {
		return nil
	}

	return schema
}

// enumValueMismatch returns the reasons why a schema rejects an enum value, or nil when it accepts it.
//
// It also returns nil for a schema that can't be built, e.g. with a $ref that does not resolve.
func (s *SpecValidator) enumValueMismatch(schema *spec.Schema, at pathSegments, value any, opts *SchemaValidatorOptions) []error {
	red := s.validateValueAgainstSchema(schema, at, value, opts)
	if red == nil {
		return nil
	}
	// red may go back to the pool, and its slice of errors with it
	reasons := slices.Clone(red.Errors)
	if red.wantsRedeemOnMerge {
		redeemResult(red)
	}

	for _, err := range reasons {
		var coded errors.Error
		if stderrors.As(err, &coded) && coded.Code() == InternalErrorCode {
			return nil
		}
	}

	return reasons
}
