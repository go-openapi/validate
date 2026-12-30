// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func TestSpec_Ancestry(t *testing.T) {
	t.Parallel()

	const (
		base = `"Base":{"type":"object","properties":{"id":{"type":"string"}}},`
		dog  = `"Dog":{"allOf":[{"$ref":"#/definitions/Base"},{"properties":{"d":{"type":"string"}}}]},`
		cat  = `"Cat":{"allOf":[{"$ref":"#/definitions/Base"},{"properties":{"c":{"type":"string"}}}]},`
	)

	circular := func(name, ancestor string) string {
		return circularAncestryDefinitionMsg(name, []string{ancestor}).Error()
	}
	diamond := func(name, ancestor, first, second string) string {
		return diamondAncestryDefinitionMsg(name, diamondAncestor{Ancestor: ancestor, Paths: [2]string{first, second}}).Error()
	}

	for _, tc := range []struct {
		name        string
		definitions string
		expected    []string
	}{
		{
			name:        "linear ancestry",
			definitions: base + dog + `"X":{"allOf":[{"$ref":"#/definitions/Dog"},{"properties":{"x":{"type":"string"}}}]}`,
		},
		{
			name: "two unrelated bases",
			definitions: base + `"Toy":{"properties":{"t":{"type":"string"}}},` +
				`"X":{"allOf":[{"$ref":"#/definitions/Base"},{"$ref":"#/definitions/Toy"}]}`,
		},
		{
			name:        "recursion through a property",
			definitions: `"X":{"allOf":[{"properties":{"next":{"$ref":"#/definitions/X"}}}]}`,
		},
		{
			name:        "diamond",
			definitions: base + dog + cat + `"CatDog":{"allOf":[{"$ref":"#/definitions/Dog"},{"$ref":"#/definitions/Cat"}]}`,
			expected: []string{diamond("CatDog", "#/definitions/Base",
				"#/definitions/Dog -> #/definitions/Base", "#/definitions/Cat -> #/definitions/Base")},
		},
		{
			name: "diamond on an ancestor without properties",
			definitions: `"Base":{"type":"object"},` + dog + cat +
				`"CatDog":{"allOf":[{"$ref":"#/definitions/Dog"},{"$ref":"#/definitions/Cat"}]}`,
			expected: []string{diamond("CatDog", "#/definitions/Base",
				"#/definitions/Dog -> #/definitions/Base", "#/definitions/Cat -> #/definitions/Base")},
		},
		{
			name:        "ancestor and descendant of that ancestor",
			definitions: base + dog + `"X":{"allOf":[{"$ref":"#/definitions/Base"},{"$ref":"#/definitions/Dog"}]}`,
			expected: []string{diamond("X", "#/definitions/Base",
				"#/definitions/Base", "#/definitions/Dog -> #/definitions/Base")},
		},
		{
			name:        "same ancestor twice",
			definitions: base + `"X":{"allOf":[{"$ref":"#/definitions/Base"},{"$ref":"#/definitions/Base"}]}`,
			expected:    []string{diamond("X", "#/definitions/Base", "#/definitions/Base", "#/definitions/Base")},
		},
		{
			name: "diamond through a definition that is only a $ref",
			definitions: base + `"Alias":{"$ref":"#/definitions/Base"},` +
				`"X":{"allOf":[{"$ref":"#/definitions/Alias"},{"$ref":"#/definitions/Base"}]}`,
			expected: []string{diamond("X", "#/definitions/Base",
				"#/definitions/Alias -> #/definitions/Base", "#/definitions/Base")},
		},
		{
			name: "two spellings of the same $ref",
			definitions: `"a b":{"type":"object"},` +
				`"X":{"allOf":[{"$ref":"#/definitions/a%20b"},{"$ref":"#/definitions/a b"}]}`,
			expected: []string{diamond("X", "#/definitions/a b", "#/definitions/a b", "#/definitions/a b")},
		},
		{
			name:        "self cycle",
			definitions: `"X":{"allOf":[{"$ref":"#/definitions/X"}]}`,
			expected:    []string{circular("X", "#/definitions/X")},
		},
		{
			name:        "self cycle in a nested allOf",
			definitions: `"X":{"allOf":[{"allOf":[{"$ref":"#/definitions/X"}]}]}`,
			expected:    []string{circular("X", "#/definitions/X")},
		},
		{
			name:        "self cycle on an escaped name",
			definitions: `"a/b":{"allOf":[{"$ref":"#/definitions/a~1b"}]}`,
			expected:    []string{circular("a/b", "#/definitions/a~1b")},
		},
		{
			name:        "ancestor that is its own ancestor",
			definitions: `"Loop":{"allOf":[{"$ref":"#/definitions/Loop"}]},"A":{"allOf":[{"$ref":"#/definitions/Loop"}]}`,
			expected:    []string{circular("A", "#/definitions/Loop"), circular("Loop", "#/definitions/Loop")},
		},
		{
			name:        "cycle through a definition that is only a $ref",
			definitions: `"Alias":{"$ref":"#/definitions/X"},"X":{"allOf":[{"$ref":"#/definitions/Alias"}]}`,
			expected:    []string{circular("X", "#/definitions/X")},
		},
		{
			name:        "ancestor that is a $ref to itself",
			definitions: `"A":{"$ref":"#/definitions/A"},"X":{"allOf":[{"$ref":"#/definitions/A"}]}`,
			expected:    []string{circular("X", "#/definitions/A")},
		},
		{
			name: "ancestors that are $refs to each other",
			definitions: `"A":{"$ref":"#/definitions/B"},"B":{"$ref":"#/definitions/A"},` +
				`"X":{"allOf":[{"$ref":"#/definitions/A"}]}`,
			expected: []string{circular("X", "#/definitions/A")},
		},
		{
			name: "cycle after a diamond",
			definitions: base + dog + `"X":{"allOf":[{"$ref":"#/definitions/Base"},` +
				`{"$ref":"#/definitions/Dog"},{"$ref":"#/definitions/X"}]}`,
			expected: []string{circular("X", "#/definitions/X")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			doc := `{"swagger":"2.0","info":{"title":"t","version":"1"},"paths":{},"definitions":{` + tc.definitions + `}}`

			t.Run("from memory", func(t *testing.T) {
				analyzed, err := loads.Analyzed(json.RawMessage(doc), "")
				require.NoError(t, err)
				assertAncestryErrors(t, analyzed, tc.expected)
			})

			// a document with a file path resolves its $refs with another resolver
			t.Run("from a file", func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "swagger.json")
				require.NoError(t, os.WriteFile(file, []byte(doc), 0o600))
				analyzed, err := loads.Spec(file)
				require.NoError(t, err)
				assertAncestryErrors(t, analyzed, tc.expected)
			})
		})
	}
}

// TestSpec_AncestryLadder composes each definition twice from the next one.
// The document holds n*n/2 diamonds and 2^n paths.
func TestSpec_AncestryLadder(t *testing.T) {
	t.Parallel()

	const n = 100 // below maxAncestryDepth
	var definitions strings.Builder
	for i := range n {
		fmt.Fprintf(&definitions,
			`"D%03[1]d":{"allOf":[{"$ref":"#/definitions/D%03[2]d"},{"$ref":"#/definitions/D%03[2]d"}]},`, i, i+1)
	}
	doc := `{"swagger":"2.0","info":{"title":"t","version":"1"},"paths":{},"definitions":{` +
		definitions.String() + `"D100":{"type":"object"}}}`

	analyzed, err := loads.Analyzed(json.RawMessage(doc), "")
	require.NoError(t, err)

	validator := NewSpecValidator(analyzed.Schema(), strfmt.Default)
	validator.spec = analyzed
	validator.Options.ContinueOnErrors = true

	res := validator.validateDuplicatePropertyNames()
	require.Len(t, res.Errors, n) // one per definition
	for _, err := range res.Errors {
		// two elided paths of 8 $refs
		assert.Less(t, len(err.Error()), 600)
	}
}

func TestSpec_AncestryDepth(t *testing.T) {
	t.Parallel()

	// D000 has maxAncestryDepth+2 ancestors, D002 has maxAncestryDepth
	const n = maxAncestryDepth + 2
	var definitions strings.Builder
	for i := range n {
		fmt.Fprintf(&definitions, `"D%03d":{"allOf":[{"$ref":"#/definitions/D%03d"}]},`, i, i+1)
	}
	doc := `{"swagger":"2.0","info":{"title":"t","version":"1"},"paths":{},"definitions":{` +
		definitions.String() + fmt.Sprintf(`"D%03d":{"type":"object"}}}`, n)

	analyzed, err := loads.Analyzed(json.RawMessage(doc), "")
	require.NoError(t, err)

	assertAncestryErrors(t, analyzed, []string{
		tooDeepAncestryDefinitionMsg("D000", maxAncestryDepth).Error(),
		tooDeepAncestryDefinitionMsg("D001", maxAncestryDepth).Error(),
	})
}

func assertAncestryErrors(t *testing.T, doc *loads.Document, expected []string) {
	t.Helper()

	validator := NewSpecValidator(doc.Schema(), strfmt.Default)
	validator.Options.ContinueOnErrors = false
	res, _ := validator.Validate(doc)

	if len(expected) == 0 {
		assert.Empty(t, res.Errors)

		return
	}

	// validation stops on the first definition with a faulty ancestry
	require.Len(t, res.Errors, 1)
	assert.EqualT(t, expected[0], res.Errors[0].Error())

	validator = NewSpecValidator(doc.Schema(), strfmt.Default)
	validator.spec = doc
	validator.Options.ContinueOnErrors = true
	res = validator.validateDuplicatePropertyNames()

	messages := make([]string, 0, len(res.Errors))
	for _, err := range res.Errors {
		messages = append(messages, err.Error())
	}
	assert.Equal(t, expected, messages)
}
