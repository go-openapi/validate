// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"fmt"
	"regexp"
	"sync"

	"github.com/go-openapi/errors"
)

// RegexpMatcher is a compiled regular expression, such as a [regexp.Regexp]. It must be safe for concurrent use.
type RegexpMatcher interface {
	// MatchString returns true if data matches the regular expression.
	//
	// A library that gives up, for example after a timeout, must return false: the string is then rejected.
	// A key of patternProperties is different: the schema of a pattern that returns false does not apply to the key.
	MatchString(data string) bool
}

// RegexpCompiler compiles a regular expression. It must be safe for concurrent use.
//
// Use it to support patterns that the standard library rejects, such as the lookahead in "^(?!x)[a-z]+$".
type RegexpCompiler func(pattern string) (RegexpMatcher, error)

// RegexpEngine compiles the patterns of a schema or a spec, and keeps the compiled ones for as long as it lives.
//
// It is safe for concurrent use.
type RegexpEngine struct {
	compile  RegexpCompiler
	matchers sync.Map // string -> RegexpMatcher
}

// NewRegexpEngine builds a [RegexpEngine]. A nil compiler stands for the standard library.
func NewRegexpEngine(compile RegexpCompiler) *RegexpEngine {
	if compile == nil {
		compile = func(pattern string) (RegexpMatcher, error) { return regexp.Compile(pattern) }
	}

	return &RegexpEngine{compile: compile}
}

// WithRegexpEngine sets the engine for the patterns of the schema or the spec to validate.
//
// Without an engine, or with a nil one, the patterns are compiled by the standard library. [SpecValidator] releases them
// with the validator. [AgainstSchema] and [SchemaValidator] keep them until the program ends.
//
// Share an engine between validators to compile each pattern once. To validate schemas from an untrusted source,
// use an engine that you release afterwards.
//
// The engine does not apply to the patterns of the schema given to [NewSpecValidator]: these use the standard library.
func WithRegexpEngine(engine *RegexpEngine) Option {
	return func(svo *SchemaValidatorOptions) {
		svo.regexpEngine = engine
	}
}

// matcher returns the compiled pattern. A nil engine uses the standard library and the cache of the package.
func (e *RegexpEngine) matcher(pattern string) (RegexpMatcher, error) {
	if e == nil {
		return compileRegexp(pattern)
	}

	if cached, ok := e.matchers.Load(pattern); ok {
		return cached.(RegexpMatcher), nil //nolint:forcetypeassert // the map only holds matchers
	}

	matcher, err := e.compile(pattern)
	if err != nil {
		return nil, err
	}
	cached, _ := e.matchers.LoadOrStore(pattern, matcher)

	return cached.(RegexpMatcher), nil //nolint:forcetypeassert // the map only holds matchers
}

// validate returns an error if data does not match the pattern.
func (e *RegexpEngine) validate(path, in, data, pattern string) *errors.Validation {
	matcher, err := e.matcher(pattern)
	if err != nil {
		return errors.FailedPattern(path, in, fmt.Sprintf("%s, but pattern is invalid: %s", pattern, err.Error()), data)
	}
	if !matcher.MatchString(data) {
		return errors.FailedPattern(path, in, pattern, data)
	}

	return nil
}
