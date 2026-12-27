// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// cents is a decimal type declared as a struct. It writes two decimals.
type cents struct{ value int64 }

func (c cents) String() string               { return fmt.Sprintf("%d.%02d", c.value/100, c.value%100) }
func (c cents) MarshalJSON() ([]byte, error) { return []byte(c.String()), nil }
func (c *cents) UnmarshalJSON(data []byte) error {
	f, err := strconv.ParseFloat(string(data), 64)
	c.value = int64(f * 100)

	return err
}

func atMostTwoDecimals(data string) bool {
	_, decimals, _ := strings.Cut(data, ".")

	return len(decimals) <= 2
}

func isInteger(data string) bool {
	_, ok := new(big.Int).SetString(data, 10)

	return ok
}

// numberFormats returns a registry with "cents" for a number, and "huge-int" for an integer.
func numberFormats(t *testing.T) strfmt.Registry { //nolint:ireturn // the validators take this interface
	t.Helper()
	registry := strfmt.NewFormats()
	extended, ok := registry.(strfmt.ExtendedRegistry)
	require.TrueT(t, ok)
	require.NoError(t, extended.AddNumber(numberType, "cents", new(cents), atMostTwoDecimals))
	require.NoError(t, extended.AddNumber(integerType, "huge-int", new(big.Int), isInteger))

	return registry
}

// legacyRegistry hides the methods of [strfmt.SchemaRegistry].
type legacyRegistry struct{ strfmt.Registry }

func TestNumberFormatAgainstSchema(t *testing.T) {
	registry := numberFormats(t)
	const above64Bits = "12345678901234567891"

	for _, tc := range []struct {
		title, schema string
		data          any
		wantErr       string
	}{
		{"float64", `{"type":"number","format":"cents"}`, 1.25, ""},
		{"float64 with too many decimals", `{"type":"number","format":"cents"}`, 1.255, "must be of type cents"},
		{"json.Number keeps its digits", `{"type":"number","format":"cents"}`, json.Number("1.250"), "must be of type cents"},
		{"without a type", `{"format":"cents"}`, 1.255, "must be of type cents"},
		{"several types", `{"type":["string","number"],"format":"cents"}`, 1.255, "must be of type cents"},
		{"native integer", `{"type":"number","format":"cents"}`, 3, ""},
		{"format of another type", `{"type":"integer","format":"cents"}`, 3, ""},
		{"string value", `{"type":"string","format":"cents"}`, "abc", ""},
		{"string instead of a number", `{"type":"number","format":"cents"}`, "1.25", "must be of type number"},

		{"Go type", `{"type":"number","format":"cents"}`, cents{125}, ""},
		{"pointer to the Go type", `{"type":"number","format":"cents"}`, &cents{125}, ""},
		{"Go type below the minimum", `{"type":"number","format":"cents","minimum":2}`, cents{125}, "greater than or equal to 2"},
		{"Go type for a string", `{"type":"string"}`, cents{125}, "must be of type string"},

		{"integer", `{"type":"integer","format":"huge-int"}`, 3.0, ""},
		{"decimals in an integer", `{"type":"integer","format":"huge-int"}`, 1.5, "must be of type huge-int"},
		{"json.Number above 64 bits", `{"type":"integer","format":"huge-int"}`, json.Number(above64Bits), ""},
		{"json.Number above 64 bits and the maximum", `{"type":"integer","format":"huge-int","maximum":10}`, json.Number(above64Bits), "less than or equal to 10"},
		{"json.Number above 64 bits without a format", `{"type":"integer"}`, json.Number(above64Bits), "invalid type conversion"},
		{"json.Number above 64 bits with a native format", `{"type":"integer","format":"int64"}`, json.Number(above64Bits), "invalid type conversion"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			var schema spec.Schema
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &schema))

			for _, recycle := range []bool{false, true} {
				err := AgainstSchema(&schema, tc.data, registry, WithRecycleValidators(recycle))
				if tc.wantErr == "" {
					require.NoError(t, err)
					continue
				}
				require.Error(t, err)
				assert.StringContainsT(t, err.Error(), tc.wantErr)
			}
		})
	}
}

func TestNumberFormatParameter(t *testing.T) {
	registry := numberFormats(t)

	big := spec.QueryParam("n").Typed(integerType, "huge-int").WithMaximum(1e30, false)
	assert.Empty(t, NewParamValidator(big, registry).Validate(1e20).Errors)
	assert.NotEmpty(t, NewParamValidator(big, registry).Validate(1e31).Errors)
	assert.NotEmpty(t, NewParamValidator(big, strfmt.Default).Validate(1e20).Errors, "without the format, an integer has 64 bits")

	price := spec.QueryParam("n").Typed(numberType, "cents")
	assert.Empty(t, NewParamValidator(price, registry).Validate(1.25).Errors)
	assert.NotEmpty(t, NewParamValidator(price, registry).Validate(1.255).Errors)
	assert.Empty(t, NewParamValidator(price, registry).Validate(cents{125}).Errors)
}

func TestNumberFormatHeaderAndItems(t *testing.T) {
	registry := numberFormats(t)

	header := spec.ResponseHeader().Typed(numberType, "cents")
	assert.Empty(t, NewHeaderValidator("X-Price", header, registry).Validate(1.25).Errors)
	assert.NotEmpty(t, NewHeaderValidator("X-Price", header, registry).Validate(1.255).Errors)

	prices := spec.QueryParam("n").CollectionOf(spec.NewItems().Typed(numberType, "cents"), "csv")
	assert.Empty(t, NewParamValidator(prices, registry).Validate([]any{1.25, 2.5}).Errors)
	assert.NotEmpty(t, NewParamValidator(prices, registry).Validate([]any{1.25, 1.255}).Errors)
}

// evenRegistry is a [strfmt.SchemaRegistry] that does not come from strfmt. It only knows even integers.
type evenRegistry struct{ strfmt.Registry }

type even int64

func (evenRegistry) FormatType(swaggerType, format string) (reflect.Type, bool) {
	return reflect.TypeFor[even](), swaggerType == integerType && format == "even"
}

func (evenRegistry) SchemaInfo(goType reflect.Type) (swaggerType, format string, ok bool) {
	return integerType, "even", goType == reflect.TypeFor[even]()
}

func (evenRegistry) ContainsName(format string) bool { return format == "even" }

func (evenRegistry) Validates(_, data string) bool {
	n, err := strconv.ParseInt(data, 10, 64)

	return err == nil && n%2 == 0
}

func TestCustomSchemaRegistry(t *testing.T) {
	registry := evenRegistry{strfmt.NewFormats()}
	schema := new(spec.Schema).Typed(integerType, "even")

	for _, valid := range []any{4, 4.0, json.Number("4"), even(4)} {
		require.NoErrorf(t, AgainstSchema(schema, valid, registry), "%T", valid)
	}
	for _, invalid := range []any{3, 3.0, json.Number("3"), even(3)} {
		require.Errorf(t, AgainstSchema(schema, invalid, registry), "%T", invalid)
	}
}

func TestLegacyRegistry(t *testing.T) {
	registry := legacyRegistry{numberFormats(t)}

	date := spec.StringProperty().Typed(stringType, "date")
	require.NoError(t, AgainstSchema(date, "2026-12-25", registry))
	require.Error(t, AgainstSchema(date, "nope", registry))

	price := new(spec.Schema).Typed(numberType, "cents")
	require.NoError(t, AgainstSchema(price, 1.255, registry), "only strfmt.SchemaRegistry resolves number formats")
}

const unknownFormatsDoc = `{
	"swagger": "2.0",
	"info": {"title": "t", "version": "1"},
	"parameters": {"p": {"name": "p", "in": "query", "type": "string", "format": "nope"}},
	"responses": {"r": {"description": "d", "headers": {"X-A": {"type": "integer", "format": "nope"}}}},
	"paths": {"/a": {
		"parameters": [{"name": "q", "in": "query", "type": "number", "format": "huge-int"}],
		"get": {
			"parameters": [
				{"name": "ids", "in": "query", "type": "array", "items": {"type": "array", "items": {"type": "integer", "format": "duration"}}},
				{"name": "ok", "in": "query", "type": "array", "items": {"type": "number", "format": "cents"}},
				{"$ref": "#/parameters/p"}
			],
			"responses": {"200": {
				"description": "d",
				"headers": {"X-B": {"type": "string", "format": "nope"}},
				"schema": {"type": "array", "items": {"type": "string", "format": "nope"}}
			}}
		}
	}},
	"definitions": {
		"bad": {"type": "object", "properties": {"a": {"type": "string", "format": "int64"}}},
		"ok": {"type": "object", "properties": {
			"a": {"type": "string", "format": "datetime"},
			"b": {"type": "integer", "format": "huge-int"},
			"c": {"type": "number", "format": "double"},
			"d": {"type": "integer", "format": "uint8"},
			"e": {"format": "date"},
			"f": {"format": "cents"},
			"g": {"type": ["null", "string"], "format": "date-time"}
		}}
	}
}`
