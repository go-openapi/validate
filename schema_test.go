// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/swag/conv"
)

func TestSchemaValidator_Validate_Pattern(t *testing.T) {
	schemaJSON := `
{
    "properties": {
        "name": {
            "type": "string",
            "pattern": "^[A-Za-z]+$",
            "minLength": 1
        },
        "place": {
            "type": "string",
            "pattern": "^[A-Za-z]+$",
            "minLength": 1
        }
    },
    "required": [
        "name"
    ]
}`

	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(schemaJSON), schema))

	var input map[string]any
	inputJSON := `{"name": "Ivan"}`

	require.NoError(t, json.Unmarshal([]byte(inputJSON), &input))
	require.NoError(t, AgainstSchema(schema, input, strfmt.Default))

	input["place"] = json.Number("10")

	require.Error(t, AgainstSchema(schema, input, strfmt.Default))
}

func TestSchemaValidator_PatternProperties(t *testing.T) {
	schemaJSON := `
{
    "properties": {
        "name": {
            "type": "string",
            "pattern": "^[A-Za-z]+$",
            "minLength": 1
        }
	},
    "patternProperties": {
	  "address-[0-9]+": {
         "type": "string",
         "pattern": "^[\\s|a-z]+$"
	  }
    },
    "required": [
        "name"
    ],
	"additionalProperties": false
}`

	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(schemaJSON), schema))

	var input map[string]any

	// ok
	inputJSON := `{"name": "Ivan","address-1": "sesame street"}`
	require.NoError(t, json.Unmarshal([]byte(inputJSON), &input))
	require.NoError(t, AgainstSchema(schema, input, strfmt.Default))

	// fail pattern regexp
	input["address-1"] = "1, Sesame Street"
	require.Error(t, AgainstSchema(schema, input, strfmt.Default))

	// fail patternProperties regexp
	inputJSON = `{"name": "Ivan","address-1": "sesame street","address-A": "address"}`
	require.NoError(t, json.Unmarshal([]byte(inputJSON), &input))
	require.Error(t, AgainstSchema(schema, input, strfmt.Default))
}

func TestSchemaValidator_Panic(t *testing.T) {
	assert.PanicsWithValue(t, `Invalid schema provided to SchemaValidator: object has no field "pointer-to-nowhere": JSON pointer error`, schemaValidatorPanicker)
}

func schemaValidatorPanicker() {
	schemaJSON := `
{
    "$ref": "#/pointer-to-nowhere"
}`

	schema := new(spec.Schema)
	_ = json.Unmarshal([]byte(schemaJSON), schema)

	var input map[string]any

	// ok
	inputJSON := `{"name": "Ivan","address-1": "sesame street"}`
	_ = json.Unmarshal([]byte(inputJSON), &input)
	// panics
	_ = AgainstSchema(schema, input, strfmt.Default)
}

// Test edge cases in schemaValidator which are difficult
// to simulate with specs.
func TestSchemaValidator_EdgeCases(t *testing.T) {
	var s *SchemaValidator

	res := s.Validate("123")
	assert.NotNil(t, res)
	assert.TrueT(t, res.IsValid())

	s = NewSchemaValidator(nil, nil, "", strfmt.Default)
	assert.Nil(t, s)

	v := "ABC"
	b := s.Applies(v, reflect.String)
	assert.FalseT(t, b)

	sp := spec.Schema{}
	b = s.Applies(&sp, reflect.Struct)
	assert.TrueT(t, b)

	spp := spec.Float64Property()

	s = NewSchemaValidator(spp, nil, "", strfmt.Default)

	s.SetPath("path")
	assert.EqualT(t, "path", s.Path)

	r := s.Validate(nil)
	assert.NotNil(t, r)
	assert.FalseT(t, r.IsValid())

	// Validating json.Number data against number|float64
	j := json.Number("123")
	r = s.Validate(j)
	assert.TrueT(t, r.IsValid())

	// Validating json.Number data against integer|int32
	spp = spec.Int32Property()
	s = NewSchemaValidator(spp, nil, "", strfmt.Default)
	j = json.Number("123")
	r = s.Validate(j)
	assert.TrueT(t, r.IsValid())

	bignum := conv.FormatFloat(math.MaxFloat64)
	j = json.Number(bignum)
	r = s.Validate(j)
	assert.FalseT(t, r.IsValid())

	// Validating incorrect json.Number data
	spp = spec.Float64Property()
	s = NewSchemaValidator(spp, nil, "", strfmt.Default)
	j = json.Number("AXF")
	r = s.Validate(j)
	assert.FalseT(t, r.IsValid())
}

func TestSchemaValidator_SchemaOptions(t *testing.T) {
	schemaJSON := `
{
	"properties": {
		"spec": {
			"properties": {
				"replicas": {
					"type": "integer"
				}
			}
		}
	}
}`

	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(schemaJSON), schema))

	var input map[string]any
	inputJSON := `{"spec": {"items": ["foo", "bar"], "replicas": 1}}`
	require.NoError(t, json.Unmarshal([]byte(inputJSON), &input))

	// "items" is a name chosen by the user: the schema does not describe a schema
	for _, enabled := range []bool{false, true} {
		s := NewSchemaValidator(schema, nil, "", strfmt.Default, EnableObjectArrayTypeCheck(enabled))
		assert.TrueT(t, s.Validate(input).IsValid())
	}

	// the schema describes a schema: "items" is a keyword
	describesSchema := spec.MapProperty(new(spec.Schema).
		SetProperty("type", *spec.StringProperty()).
		SetProperty("items", spec.Schema{}))

	s := NewSchemaValidator(describesSchema, nil, "", strfmt.Default, EnableObjectArrayTypeCheck(false))
	assert.TrueT(t, s.Validate(input).IsValid())

	s = NewSchemaValidator(describesSchema, nil, "", strfmt.Default, EnableObjectArrayTypeCheck(true))
	assert.FalseT(t, s.Validate(input).IsValid())
}

func TestSchemaValidator_ItemsInMap(t *testing.T) {
	t.Parallel()

	schema := spec.MapProperty(spec.StringProperty())
	data := map[string]any{"items": "value"}

	require.NoError(t, AgainstSchema(schema, data, strfmt.Default))
	require.NoError(t, AgainstSchema(schema, data, strfmt.Default, SwaggerSchema(true)))
}

func TestSchemaValidator_ValidatePointerToStruct(t *testing.T) {
	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(`{
		"type": "object",
		"properties": {"count": {"type": "integer", "minimum": 1}},
		"required": ["count"]
	}`), schema))

	data := &struct {
		Count int `json:"count"`
	}{Count: 1}
	require.NoError(t, AgainstSchema(schema, &data, strfmt.Default))

	data.Count = 0
	require.Error(t, AgainstSchema(schema, &data, strfmt.Default))
}

func TestSchemaValidator_TypeArray_Issue83(t *testing.T) {
	schemaJSON := `
{
	"type": "object"
}`

	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(schemaJSON), schema))

	var input map[string]any
	inputJSON := `{"type": "array"}`

	require.NoError(t, json.Unmarshal([]byte(inputJSON), &input))
	// default behavior: jsonschema
	require.NoError(t, AgainstSchema(schema, input, strfmt.Default))

	// swagger behavior: the input is an object, not a schema
	require.NoError(t, AgainstSchema(schema, input, strfmt.Default, SwaggerSchema(true)))

	// the same input is rejected when it is checked as a schema
	schemaOfSchemas := spec.RefSchema("#/definitions/schema")
	require.NoError(t, NewSchemaValidator(
		schemaOfSchemas, spec.MustLoadSwagger20Schema(), "", strfmt.Default, SwaggerSchema(false),
	).Validate(input).AsError())
	require.ErrorContains(t, NewSchemaValidator(
		schemaOfSchemas, spec.MustLoadSwagger20Schema(), "", strfmt.Default, SwaggerSchema(true),
	).Validate(input).AsError(), "items is required")
}

func TestSchemaValidator_ArrayRulesOnSchemas(t *testing.T) {
	t.Parallel()

	const (
		noItems = "items is required"
		noType  = "type is required"
	)

	arrayWithoutItems := map[string]any{"type": "array"}
	itemsWithoutType := map[string]any{"items": map[string]any{"type": "string"}}

	for _, tc := range []struct {
		name               string
		mustHaveItems      bool
		itemsMustBeInArray bool
		data               map[string]any
		wantErr            string
	}{
		{"array without items, both rules", true, true, arrayWithoutItems, noItems},
		{"array without items, EnableArrayMustHaveItemsCheck(false)", false, true, arrayWithoutItems, ""},
		{"array without items, EnableObjectArrayTypeCheck(false)", true, false, arrayWithoutItems, noItems},
		{"array without items, no rule", false, false, arrayWithoutItems, ""},
		{"items without type, both rules", true, true, itemsWithoutType, noType},
		{"items without type, EnableArrayMustHaveItemsCheck(false)", false, true, itemsWithoutType, noType},
		{"items without type, EnableObjectArrayTypeCheck(false)", true, false, itemsWithoutType, ""},
		{"items without type, no rule", false, false, itemsWithoutType, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := NewSchemaValidator(
				spec.RefSchema("#/definitions/schema"), spec.MustLoadSwagger20Schema(), "", strfmt.Default,
				EnableArrayMustHaveItemsCheck(tc.mustHaveItems), EnableObjectArrayTypeCheck(tc.itemsMustBeInArray),
			).Validate(tc.data).AsError()
			if tc.wantErr == "" {
				require.NoError(t, err)

				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestSchemaValidator_StructValues(t *testing.T) {
	const day, moment = "2026-12-26", "2026-12-26T10:00:00.000Z"

	date := strfmt.Date(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC))
	dateTime := strfmt.DateTime(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	type event struct {
		On strfmt.Date `json:"on"`
	}
	type badEvent struct {
		On string `json:"on"`
	}
	var noDate *strfmt.Date

	const eventSchema = `{"type":"object","required":["on"],"properties":{"on":{"type":"string","format":"date"}}}`

	for _, tc := range []struct {
		title, schema string
		data          any
		wantErr       string
	}{
		{"date", `{"type":"string","format":"date"}`, date, ""},
		{"pointer to a date", `{"type":"string","format":"date"}`, &date, ""},
		{"date-time", `{"type":"string","format":"date-time"}`, dateTime, ""},
		{"time.Time", `{"type":"string","format":"date-time"}`, time.Time(dateTime), ""},
		{"date without a schema type", `{"format":"date"}`, date, ""},
		{"date for a date-time", `{"type":"string","format":"date-time"}`, date, "must be of type date-time"},
		{"date for an object", `{"type":"object"}`, date, "must be of type object"},
		{"date for an integer", `{"type":"integer"}`, date, "must be of type integer"},
		{"date in enum", `{"type":"string","format":"date","enum":["` + day + `"]}`, date, ""},
		{"date-time in enum", `{"type":"string","format":"date-time","enum":["` + moment + `"]}`, dateTime, ""},
		{"date not in enum", `{"type":"string","format":"date","enum":["2020-01-01"]}`, date, "should be one of"},
		{"pattern", `{"type":"string","format":"date","pattern":"^2020"}`, date, "should match"},
		{"dates in an array", `{"type":"array","items":{"type":"string","format":"date"}}`, []strfmt.Date{date, date}, ""},
		{"dates in a map", `{"type":"object","additionalProperties":{"type":"string","format":"date"}}`, map[string]any{"a": date}, ""},
		{"other formats based on a struct", `{"type":"string","format":"ulid"}`, strfmt.NewULIDZero(), ""},

		{"struct", eventSchema, event{On: date}, ""},
		{"struct with a bad property", eventSchema, badEvent{On: "nope"}, "on in body must be of type date"},
		{"struct for a string", `{"type":"string"}`, event{On: date}, "must be of type string"},

		{"nil pointer", `{"type":"string","format":"date"}`, noDate, "must be of type string"},
		{"nil pointer with nullable", `{"type":"string","format":"date","nullable":true}`, noDate, ""},
	} {
		t.Run(tc.title, func(t *testing.T) {
			var schema spec.Schema
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &schema))

			for _, recycle := range []bool{false, true} {
				err := AgainstSchema(&schema, tc.data, strfmt.Default, WithRecycleValidators(recycle))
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

// arrayID is an array that writes its own text, like the UUID type of package uuid (go1.27).
type arrayID [2]byte

func (a arrayID) MarshalText() ([]byte, error) { return hex.AppendEncode(nil, a[:]), nil }

func TestSchemaValidator_ArrayValues(t *testing.T) {
	id := arrayID{0xab, 0xcd}
	objectID := strfmt.NewObjectId("507f1f77bcf86cd799439011")
	var noID *arrayID

	for _, tc := range []struct {
		title, schema string
		data          any
		wantErr       string
	}{
		{"text", `{"type":"string","pattern":"^abcd$"}`, id, ""},
		{"pointer", `{"type":"string","pattern":"^abcd$"}`, &id, ""},
		{"bad text", `{"type":"string","pattern":"^1234$"}`, id, "should match"},
		{"bad format", `{"type":"string","format":"uuid"}`, id, "must be of type uuid"},
		{"in a slice", `{"type":"array","items":{"type":"string","maxLength":4}}`, []arrayID{id, id}, ""},
		{"nil pointer", `{"type":"string"}`, noID, "must be of type string"},
		{"ObjectId", `{"type":"string","format":"bsonobjectid"}`, objectID, ""},
		{"ObjectId for another format", `{"type":"string","format":"uuid"}`, objectID, "must be of type uuid"},
		{"array without a marshaler", `{"type":"string"}`, [2]byte{1, 2}, "must be of type string"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			var schema spec.Schema
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &schema))

			for _, recycle := range []bool{false, true} {
				err := AgainstSchema(&schema, tc.data, strfmt.Default, WithRecycleValidators(recycle))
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
