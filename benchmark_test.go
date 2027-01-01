// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/require"
)

func Benchmark_KubernetesSpec(b *testing.B) {
	fp := filepath.Join("testdata", "go-swagger", "canary", "kubernetes", "swagger.json")
	doc, err := loads.Spec(fp)
	require.NoError(b, err)
	require.NotNil(b, doc)

	b.Run("validating kubernetes API", func(b *testing.B) {
		b.ResetTimer()
		b.ReportAllocs()

		for b.Loop() {
			validator := NewSpecValidator(doc.Schema(), strfmt.Default)
			validator.Options.SkipSchemataResult = true
			res, _ := validator.Validate(doc)
			if res == nil || !res.IsValid() {
				b.FailNow()
			}
		}
	})
}

// Benchmark_AgainstSchemaArray validates a large array of small objects, with no $ref to expand.
func Benchmark_AgainstSchemaArray(b *testing.B) {
	const size = 10000

	schema := new(spec.Schema)
	require.NoError(b, json.Unmarshal([]byte(`{
		"type": "array",
		"minItems": 1,
		"items": {
			"type": "object",
			"properties": {
				"id": {"type": "integer", "minimum": 0},
				"name": {"type": "string", "minLength": 1},
				"tags": {"type": "array", "items": {"type": "string"}}
			}
		}
	}`), schema))

	data := make([]any, size)
	for i := range data {
		data[i] = map[string]any{"id": float64(i), "name": "x", "tags": []any{"a", "b", "c"}}
	}

	b.ReportAllocs()

	for b.Loop() {
		if err := AgainstSchema(schema, data, strfmt.Default); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark_PetstoreSpec validates a small spec, loaded again before each validation.
func Benchmark_PetstoreSpec(b *testing.B) {
	fp := filepath.Join("testdata", "petstore", "swagger.json")

	b.ReportAllocs()

	for b.Loop() {
		b.StopTimer()
		doc, err := loads.Spec(fp)
		require.NoError(b, err)
		b.StartTimer()

		validator := NewSpecValidator(doc.Schema(), strfmt.Default)
		validator.Options.SkipSchemataResult = true
		res, _ := validator.Validate(doc)
		if res == nil || !res.IsValid() {
			b.FailNow()
		}
	}
}

// Benchmark_AgainstSchemaRecursive validates nested objects against 5 definitions that all refer to one another.
func Benchmark_AgainstSchemaRecursive(b *testing.B) {
	const (
		definitions = 5
		depth       = 4
	)

	newSchema := func() *spec.Schema {
		schema := new(spec.Schema).Typed("object", "")
		schema.Definitions = make(spec.Definitions, definitions)
		for i := range definitions {
			definition := new(spec.Schema).Typed("object", "")
			for j := range definitions {
				definition.SetProperty(fmt.Sprintf("p%d", j), *spec.RefSchema(fmt.Sprintf("#/definitions/D%d", j)))
			}
			schema.Definitions[fmt.Sprintf("D%d", i)] = *definition
		}

		return schema.SetProperty("root", *spec.RefSchema("#/definitions/D0"))
	}

	var nested func(int) map[string]any
	nested = func(level int) map[string]any {
		object := make(map[string]any, definitions)
		if level > 0 {
			for i := range definitions {
				object[fmt.Sprintf("p%d", i)] = nested(level - 1)
			}
		}

		return object
	}
	data := map[string]any{"root": nested(depth)}

	b.ReportAllocs()

	for b.Loop() {
		b.StopTimer()
		schema := newSchema()
		b.StartTimer()

		if err := AgainstSchema(schema, data, strfmt.Default); err != nil {
			b.Fatal(err)
		}
	}
}
