// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package testintegration

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-openapi/jsonpointer"
	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
	"github.com/go-openapi/validate"
)

// testdata is the root package's fixture directory.
var testdata = filepath.Join("..", "..", "testdata")

// TestPointerResolution_EveryFixture checks that no document in the corpus reports a location that addresses nothing.
//
// Each fixture runs as its own parallel subtest, so the corpus spreads over the available CPUs
// and the test report shows the time spent on each fixture.
//
// The test skips under -race: it checks the pointers of every finding, not concurrency,
// and validating the 152 fixtures under the race detector costs about 650 s on a CI runner.
// The integration workflow runs it without -race.
func TestPointerResolution_EveryFixture(t *testing.T) {
	if raceEnabled {
		t.Skip("skipped under -race: the integration workflow runs it without the race detector")
	}
	t.Parallel()

	var files []string
	for _, pattern := range []string{
		filepath.Join(testdata, "validation", "*.json"),
		filepath.Join(testdata, "validation", "*.yaml"),
		filepath.Join(testdata, "bugs", "*", "*.json"),
		filepath.Join(testdata, "bugs", "*", "*.yaml"),
		filepath.Join(testdata, "go-swagger", "*", "*", "*.json"),
		filepath.Join(testdata, "go-swagger", "*", "*", "*.yaml"),
		filepath.Join(testdata, "petstore", "*.json"),
	} {
		matched, err := filepath.Glob(pattern)
		require.NoError(t, err)
		files = append(files, matched...)
	}
	require.NotEmpty(t, files)

	var specs, findings atomic.Int64

	// t.Run returns once every parallel subtest of the group has finished,
	// so the counters are complete when they are checked below.
	t.Run("fixtures", func(t *testing.T) {
		for _, file := range files {
			name, err := filepath.Rel(testdata, file)
			require.NoError(t, err)

			t.Run(filepath.ToSlash(name), func(t *testing.T) {
				t.Parallel()

				s, f := locateFixture(t, file)
				specs.Add(s)
				findings.Add(f)
			})
		}
	})

	t.Logf("%d specifications, %d findings", specs.Load(), findings.Load())
	require.NotZero(t, findings.Load())
}

// locateFixture validates one fixture and asserts that every finding addresses a node of the document.
//
// It returns 1 and the number of findings when the fixture was validated,
// and 0, 0 when the fixture does not load or makes the validator panic.
func locateFixture(t *testing.T, file string) (specs, findings int64) {
	t.Helper()

	doc, err := loads.Spec(file)
	if err != nil {
		// a fixture that does not even load says nothing about locations
		return 0, 0
	}

	var document any
	if err := json.Unmarshal(doc.Raw(), &document); err != nil {
		return 0, 0
	}

	// a handful of fixtures are deliberately degenerate
	defer func() { _ = recover() }()

	validator := validate.NewSpecValidator(doc.Schema(), strfmt.Default)
	validator.Options.ContinueOnErrors = true
	res, _ := validator.Validate(doc)
	if res == nil {
		return 0, 0
	}

	for _, located := range append(res.LocatedErrors(), res.LocatedWarnings()...) {
		findings++
		assert.TrueT(t, addresses(document, located.Pointer),
			"%s: %q addresses nothing (%v)", filepath.Base(file), located.Pointer, located.Err)
	}

	return 1, findings
}

// addresses walks a JSON pointer over a decoded document, independently of the code that produced it.
//
// It is a copy of the helper of the same name in the root package's tests.
func addresses(document any, pointer string) bool {
	if pointer == "" {
		return true // the whole document
	}
	if !strings.HasPrefix(pointer, "/") {
		return false
	}

	node := document
	for token := range strings.SplitSeq(pointer[1:], "/") {
		switch held := node.(type) {
		case map[string]any:
			member, isHeld := held[jsonpointer.Unescape(token)]
			if !isHeld {
				return false
			}
			node = member
		case []any:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(held) {
				return false
			}
			node = held[index]
		default:
			return false
		}
	}

	return true
}
