// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"reflect"
	"sync"

	"github.com/go-openapi/spec"
)

// expansionCache holds the schemas expanded by a validator, for one root document.
//
// Validators never write to the schema they are given: they use the expanded schema from this cache.
// So several goroutines may share a [SchemaValidator], and each $ref left by a recursive schema is expanded once.
//
// A nil cache is valid: every call then expands the schema again.
type expansionCache struct {
	schemas sync.Map // *expandedSchema by expansionKey
}

// expandedSchema keeps the original schema along with its expansion:
// the addresses in an [expansionKey] are not reused as long as the original is reachable.
type expandedSchema struct {
	original spec.Schema
	expanded *spec.Schema
}

// swagger20MetaSchema holds the Swagger 2.0 meta-schema and its expansions, shared by all the spec validators.
//
// Expanding it takes longer than validating a small spec.
var swagger20MetaSchema = sync.OnceValue(func() *metaSchema { //nolint:gochecknoglobals // built once, never modified
	return &metaSchema{schema: spec.MustLoadSwagger20Schema(), expansions: new(expansionCache)}
})

type metaSchema struct {
	schema     *spec.Schema
	expansions *expansionCache
}

// metaSchemaFor returns the shared meta-schema if schema is the Swagger 2.0 meta-schema.
// Any other schema gets its own cache.
func metaSchemaFor(schema *spec.Schema) *metaSchema {
	if shared := swagger20MetaSchema(); reflect.DeepEqual(schema, shared.schema) {
		return shared
	}

	return &metaSchema{schema: schema, expansions: new(expansionCache)}
}

// expansionKey identifies a schema to expand.
//
// The address of a schema does not identify it, since validators use short-lived copies. These copies share their
// nested schemas, so the addresses of the nested schemas do.
type expansionKey struct {
	id, ref string

	items                                 *spec.SchemaOrArray
	additionalItems, additionalProperties *spec.SchemaOrBool
	not, allOf, oneOf, anyOf              *spec.Schema

	properties, patternProperties, definitions, dependencies uintptr
}

func newExpansionKey(schema *spec.Schema) expansionKey {
	ref := schema.Ref.String()
	if schema.ID == "" {
		// the keywords next to a $ref are ignored
		return expansionKey{ref: ref}
	}

	return expansionKey{
		id:                   schema.ID,
		ref:                  ref,
		items:                schema.Items,
		additionalItems:      schema.AdditionalItems,
		additionalProperties: schema.AdditionalProperties,
		not:                  schema.Not,
		allOf:                firstSchema(schema.AllOf),
		oneOf:                firstSchema(schema.OneOf),
		anyOf:                firstSchema(schema.AnyOf),
		properties:           reflect.ValueOf(schema.Properties).Pointer(),
		patternProperties:    reflect.ValueOf(schema.PatternProperties).Pointer(),
		definitions:          reflect.ValueOf(schema.Definitions).Pointer(),
		dependencies:         reflect.ValueOf(schema.Dependencies).Pointer(),
	}
}

func firstSchema(schemas []spec.Schema) *spec.Schema {
	if len(schemas) == 0 {
		return nil
	}

	return &schemas[0]
}

// expand returns the expansion of a schema, and leaves this schema unchanged.
func (c *expansionCache) expand(schema *spec.Schema, rootSchema any, opts *SchemaValidatorOptions) (*spec.Schema, error) {
	if c == nil {
		return expandCopy(schema, rootSchema, opts)
	}

	key := newExpansionKey(schema)
	if cached, ok := c.schemas.Load(key); ok {
		return cached.(*expandedSchema).expanded, nil //nolint:forcetypeassert // only holds this type
	}

	expanded, err := expandCopy(schema, rootSchema, opts)
	if err != nil {
		return nil, err
	}
	cached, _ := c.schemas.LoadOrStore(key, &expandedSchema{original: *schema, expanded: expanded})

	return cached.(*expandedSchema).expanded, nil //nolint:forcetypeassert // only holds this type
}

func expandCopy(schema *spec.Schema, rootSchema any, opts *SchemaValidatorOptions) (*spec.Schema, error) {
	target := *schema
	if schema.Ref.String() == "" {
		// expansion rewrites the nested schemas
		var err error
		if target, err = deepCloneSchema(*schema); err != nil {
			return nil, err
		}
	}

	if err := spec.ExpandSchemaWithOptions(&target, rootSchema, nil, opts.expandOptions(opts.relativeBase)); err != nil {
		return nil, err
	}

	return &target, nil
}
