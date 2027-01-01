// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

const notX = `^(?!x)` // rejected by the standard library

type matcherFunc func(string) bool

func (m matcherFunc) MatchString(data string) bool { return m(data) }

// notXCompiler adds support for notX to the standard library.
func notXCompiler(pattern string) (RegexpMatcher, error) {
	if pattern == notX {
		return matcherFunc(func(data string) bool { return !strings.HasPrefix(data, "x") }), nil
	}

	return regexp.Compile(pattern)
}

func TestRegexpEngine_CompilesOnce(t *testing.T) {
	var compiled atomic.Int32
	compile := func(pattern string) (RegexpMatcher, error) {
		compiled.Add(1)
		return notXCompiler(pattern)
	}

	engine := NewRegexpEngine(compile)
	schema := new(spec.Schema).Typed(stringType, "").WithPattern(notX)
	for range 3 {
		require.NoError(t, AgainstSchema(schema, "a", strfmt.Default, WithRegexpEngine(engine)))
		require.Error(t, AgainstSchema(schema, "xa", strfmt.Default, WithRegexpEngine(engine)))
	}
	assert.EqualT(t, int32(1), compiled.Load())
}

func TestWithRegexpEngine_Schema(t *testing.T) {
	const noX = `"patternProperties": {"^(?!x)": {"type": "integer"}}`

	for _, tc := range []struct {
		name, schema, data, expected string
	}{
		{"pattern, match", `{"items": {"pattern": "^(?!x)"}}`, `["a"]`, ""},
		{"pattern, no match", `{"items": {"pattern": "^(?!x)"}}`, `["a", "xa"]`, "1 in body should match '^(?!x)'"},
		{"allOf", `{"allOf": [{"pattern": "^(?!x)"}]}`, `"xa"`, "should match '^(?!x)'"},
		{"patternProperties, match", `{` + noX + `}`, `{"a": 1, "xa": "s"}`, ""},
		{"patternProperties, invalid value", `{` + noX + `}`, `{"a": "s"}`, "a in body must be of type integer"},
		{"no additionalProperties", `{"additionalProperties": false, ` + noX + `}`, `{"a": 1, "xa": 1}`, ".xa in body is a forbidden property"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := new(spec.Schema)
			require.NoError(t, json.Unmarshal([]byte(tc.schema), schema))
			var data any
			require.NoError(t, json.Unmarshal([]byte(tc.data), &data))

			res := NewSchemaValidator(schema, nil, "", strfmt.Default, WithRegexpEngine(NewRegexpEngine(notXCompiler))).Validate(data)
			if tc.expected == "" {
				assert.Empty(t, res.Errors)
				return
			}
			require.NotEmpty(t, res.Errors)
			assert.ErrorContains(t, res.Errors[0], tc.expected)
			assert.EqualT(t, strings.Contains(tc.name, "allOf"), len(res.Errors) > 1)
		})
	}
}

// allPatternsDoc has a pattern in every place where the spec validator reads one.
func allPatternsDoc(pattern, value string) string {
	r := strings.NewReplacer("PATTERN", pattern, "VALUE", value)

	return r.Replace(`{
		"swagger": "2.0", "info": {"title": "t", "version": "1"}, "produces": ["application/json"],
		"paths": {"/a": {"get": {
			"parameters": [
				{"name": "q", "in": "query", "type": "string", "pattern": "PATTERN", "default": "VALUE"},
				{"name": "l", "in": "query", "type": "array", "items": {"type": "string", "pattern": "PATTERN", "default": "VALUE"}}
			],
			"responses": {"200": {
				"description": "ok",
				"headers": {"X-A": {"type": "string", "pattern": "PATTERN", "default": "VALUE"}},
				"schema": {"type": "array", "items": {"$ref": "#/definitions/D"}},
				"examples": {"application/json": [{"p": "VALUE"}]}
			}}
		}}},
		"definitions": {"D": {
			"type": "object",
			"properties": {
				"p": {"type": "string", "pattern": "PATTERN", "default": "VALUE", "example": "VALUE"},
				"e": {"type": "string", "pattern": "PATTERN", "enum": ["VALUE"]}
			}
		}}
	}`)
}

func TestWithRegexpEngine_Spec(t *testing.T) {
	validate := func(t *testing.T, pattern, value string, options ...Option) (*Result, *Result) {
		t.Helper()
		doc := loadEnumDoc(t, allPatternsDoc(pattern, value))
		validator := NewSpecValidator(doc.Schema(), strfmt.Default, options...)
		validator.SetContinueOnErrors(true)

		return validator.Validate(doc)
	}
	engine := WithRegexpEngine(NewRegexpEngine(notXCompiler))

	t.Run("the standard library rejects the patterns", func(t *testing.T) {
		res, _ := validate(t, notX, "a")
		assert.True(t, hasMessageContaining(res.Errors, "has invalid pattern"))
	})

	t.Run("the engine accepts the patterns and the values", func(t *testing.T) {
		res, warnings := validate(t, notX, "a", engine)
		assert.Empty(t, res.Errors)
		assert.False(t, hasMessageContaining(warnings.Errors, "should match"))
	})

	t.Run("the engine rejects the values", func(t *testing.T) {
		res, warnings := validate(t, notX, "xa", engine)
		assert.False(t, hasMessageContaining(res.Errors, "invalid pattern"))
		for _, message := range []string{"q in query should match", "X-A in response should match", "D.p.default in body should match"} {
			assert.True(t, hasMessageContaining(res.Errors, message), message)
		}
		assert.True(t, hasMessageContaining(warnings.Errors, "D.p.example in body should match"))
	})

	t.Run("the patterns of the meta-schema do not use the engine", func(t *testing.T) {
		var patterns sync.Map
		_, _ = validate(t, notX, "a", WithRegexpEngine(NewRegexpEngine(func(pattern string) (RegexpMatcher, error) {
			patterns.Store(pattern, true)
			return notXCompiler(pattern)
		})))
		patterns.Range(func(pattern, _ any) bool {
			return assert.Contains(t, []any{notX, ""}, pattern)
		})
	})

	t.Run("the patterns of a spec are not kept in the cache of the package", func(t *testing.T) {
		const pattern = `^only-in-this-test$`
		_, _ = validate(t, pattern, "only-in-this-test")
		assert.NotContains(t, reDict.Load(), pattern)
	})
}

func TestWithRegexpEngine_RequiredProperty(t *testing.T) {
	schema := new(spec.Schema)
	require.NoError(t, json.Unmarshal([]byte(`{"patternProperties": {"^(?!x)": {}}}`), schema))
	validator := NewSpecValidator(spec.MustLoadSwagger20Schema(), strfmt.Default, WithRegexpEngine(NewRegexpEngine(notXCompiler)))
	at := rootPath().child("definitions").child("D")

	assert.Empty(t, validator.validateRequiredProperties("a", schemaIdentity{name: "D"}, at, at, schema).Errors)
	assert.Len(t, validator.validateRequiredProperties("xa", schemaIdentity{name: "D"}, at, at, schema).Errors, 1)
}

func TestWithRegexpEngine_Options(t *testing.T) {
	engine := NewRegexpEngine(nil)
	var options, copied SchemaValidatorOptions
	WithRegexpEngine(engine)(&options)
	for _, option := range options.Options() {
		option(&copied)
	}
	assert.Same(t, engine, copied.regexpEngine)
}
