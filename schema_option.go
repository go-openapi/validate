// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/swag/loading"
)

// SchemaValidatorOptions defines optional rules for schema validation.
type SchemaValidatorOptions struct {
	EnableObjectArrayTypeCheck    bool
	EnableArrayMustHaveItemsCheck bool
	recycleValidators             bool
	recycleResult                 bool
	skipSchemataResult            bool
	applyDefaults                 bool   // a missing property with a default counts as present
	nullableExtensions            bool   // accept null next to "x-nullable: true" or "x-isnullable: true"
	relativeBase                  string // the location of the root schema: relative $ref are resolved from there
	pathLoaderWithOptions         func(string, ...loading.Option) (json.RawMessage, error)

	regexpEngine *RegexpEngine // nil for the standard library

	// expansions holds the schemas already expanded. All the validators that share it have the same root schema.
	expansions *expansionCache

	// ownSchemata tells that the schemata to walk are already a copy of what the caller holds.
	//
	// The copy is taken once, at the entry point: the whole document in [SpecValidator.Validate],
	// the single schema in [NewSchemaValidator]. [SpecValidator] expands the parameters and the
	// responses of its copy in place.
	ownSchemata bool
}

// Option sets optional rules for schema validation.
type Option func(*SchemaValidatorOptions)

// EnableObjectArrayTypeCheck activates the swagger rule: an items must be in type: array.
//
// The rule applies to data that is itself a schema,
// i.e. when the schema to validate against declares the properties "type" and "items".
func EnableObjectArrayTypeCheck(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.EnableObjectArrayTypeCheck = enable
	}
}

// EnableArrayMustHaveItemsCheck activates the swagger rule: an array must have items defined.
//
// The rule applies to the same data as [EnableObjectArrayTypeCheck].
func EnableArrayMustHaveItemsCheck(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.EnableArrayMustHaveItemsCheck = enable
	}
}

// SwaggerSchema activates swagger schema validation rules.
func SwaggerSchema(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.EnableObjectArrayTypeCheck = enable
		svo.EnableArrayMustHaveItemsCheck = enable
	}
}

// WithRecycleValidators saves memory allocations and makes validators
// available for a single use of Validate() only.
//
// When a validator is recycled, called MUST not call the Validate() method twice.
func WithRecycleValidators(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.recycleValidators = enable
	}
}

func withRecycleResults(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.recycleResult = enable
	}
}

// WithSkipSchemataResult skips the deep audit payload stored in validation Result.
func WithSkipSchemataResult(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.skipSchemataResult = enable
	}
}

// WithApplyDefaults prepares a validation [Result] for the ApplyDefaults function of package post.
//
// When enabled, a missing property with a default value counts as present: it is not an error if this property
// is required. The schema of the property is added to [Result.FieldSchemata], unless [WithSkipSchemataResult] is set.
//
// This is disabled by default: neither JSON Schema draft 4 nor Swagger 2.0 accepts a default value in place of
// a required property.
func WithApplyDefaults(enable bool) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.applyDefaults = enable
	}
}

// WithPathLoader injects the document loader used to resolve remote and relative $ref while
// validating a schema or specification. It matches the option-aware loader signature of
// github.com/go-openapi/swag/loading (and go-openapi/loads).
//
// This lets validation resolve references through a caller-provided loader instead of the spec
// package's global default. The loader may carry any loading options — a custom HTTP client or
// timeout, authentication or custom headers, an embedded or rooted file system, and so on.
//
// One important use is confining loading of untrusted input: build the loader with loading.WithRoot
// (to confine local reads) and loading.WithHTTPClient (to restrict remote fetches), or use a
// restricted loader from go-openapi/loads. Left unset, the spec package default loader is used.
func WithPathLoader(loader func(string, ...loading.Option) (json.RawMessage, error)) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.pathLoaderWithOptions = loader
	}
}

// WithRelativeBase sets the location of the root schema: a path to a file, not a directory, or a URL.
//
// Relative $ref to other documents are resolved from there. Use it with a schema or a spec split in several files.
// By default, they are resolved from the current directory, and validators panic if they can't resolve a $ref.
//
// The root schema stands for the document at this location: a $ref from another document back to this one
// is resolved in the root schema. To validate against a schema from a spec,
// call [NewSchemaValidator] with the spec as the root schema. [AgainstSchema] only knows the schema.
//
// [NewSpecValidator] ignores this option: it uses the location of the document to validate.
func WithRelativeBase(location string) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.relativeBase = location
	}
}

// Options returns the current set of options.
func (svo SchemaValidatorOptions) Options() []Option {
	return []Option{
		EnableObjectArrayTypeCheck(svo.EnableObjectArrayTypeCheck),
		EnableArrayMustHaveItemsCheck(svo.EnableArrayMustHaveItemsCheck),
		WithRecycleValidators(svo.recycleValidators),
		withRecycleResults(svo.recycleResult),
		WithSkipSchemataResult(svo.skipSchemataResult),
		WithApplyDefaults(svo.applyDefaults),
		WithPathLoader(svo.pathLoaderWithOptions),
		WithRelativeBase(svo.relativeBase),
		WithRegexpEngine(svo.regexpEngine),
	}
}

// expandOptions builds the spec expand options for schema/$ref expansion during validation,
// carrying the injected loader (when set) so resolution can be confined. relativeBase is the location
// of the root document, from which relative $ref are resolved. If empty, they are resolved from the
// current directory.
func (svo *SchemaValidatorOptions) expandOptions(relativeBase string) *spec.ExpandOptions {
	return &spec.ExpandOptions{
		RelativeBase:          relativeBase,
		PathLoaderWithOptions: svo.pathLoaderWithOptions,
	}
}
