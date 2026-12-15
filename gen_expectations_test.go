// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-openapi/go-yaml/ast"
	"github.com/go-openapi/go-yaml/parser"
	"github.com/go-openapi/go-yaml/token"
	"github.com/go-openapi/loads"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/require"
)

// TestGenExpectations rewrites testdata/validation/expected_messages.yaml from what the
// validators actually produce.
//
// It runs in two passes. The first validates every fixture and compares the messages with the
// expectations, which gives a list of actions per expectation list: delete a stale entry, patch
// the withContinueOnErrors flag of an entry, or add a message no entry covers.
//
// The second pass parses the file with its comments, walks it, and applies the actions to the
// lists they name. The file is written back with [ast.Renderer.VerbatimFile],
// which copies every untouched line as it was written, comments included.
// A deleted entry takes the comment above it along.
// A message added to a list that already has entries is written on one line, as a flow mapping.
//
// Run it with:
//
//	SWAGGER_GEN=1 go test -run TestGenExpectations .
//
// then read the diff: a message that changed is a change in what a user is told, and each one
// needs a look before it is committed.
func TestGenExpectations(t *testing.T) {
	if os.Getenv("SWAGGER_GEN") == "" {
		t.Skip("set SWAGGER_GEN=1 to rewrite the expectations")
	}

	cfg := filepath.Join("testdata", "validation", "expected_messages.yaml")
	tested := loadTestConfig(t, cfg)

	actions := make(map[listPath][]action)
	err := filepath.Walk(filepath.Join("testdata", "validation"), func(path string, info os.FileInfo, _ error) error {
		if info.IsDir() {
			return nil
		}
		fixture, found := tested.Get(info.Name())
		if !found || fixture.ExpectedLoadError {
			return nil
		}

		spec, err := loads.Spec(path)
		if err != nil {
			t.Logf("SKIP (load error) %s: %v", path, err)
			return nil
		}

		errsStop, warnStop := runValidator(spec, false)
		errsCont, warnCont := runValidator(spec, true)

		for list, plan := range map[string][]action{
			"expectedMessages": diffExpectations(fixture.ExpectedMessages, errsStop, errsCont),
			"expectedWarnings": diffExpectations(fixture.ExpectedWarnings, warnStop, warnCont),
		} {
			if len(plan) > 0 {
				actions[listPath{fixture: info.Name(), list: list}] = plan
			}
		}

		return nil
	})
	require.NoError(t, err)

	src, err := os.ReadFile(cfg)
	require.NoError(t, err)
	file, err := parser.ParseBytes(src, parser.WithComments())
	require.NoError(t, err)

	root, isMapping := file.Docs[0].Body.(*ast.MappingNode)
	require.TrueT(t, isMapping, "%s does not hold a mapping of fixtures", cfg)

	applied := 0
	for fixture := range root.Entries() {
		name, _ := ast.KeyName(fixture.Key)
		for _, list := range []string{"expectedMessages", "expectedWarnings"} {
			path := listPath{fixture: name, list: list}
			plan, found := actions[path]
			if !found {
				continue
			}

			entry := ast.Lookup(fixture.Value, list)
			require.NotNil(t, entry, "no %s in fixture %s", list, name)
			expected := tested[name].ExpectedMessages
			if list == "expectedWarnings" {
				expected = tested[name].ExpectedWarnings
			}
			applyActions(t, path, entry, len(expected), plan)
			applied++
		}
	}
	require.EqualT(t, len(actions), applied, "some actions name a list the document does not hold")

	var out bytes.Buffer
	require.NoError(t, ast.NewRenderer(ast.WithSource(src), ast.WithIndent(2), ast.WithIndentSequence(true)).VerbatimFile(&out, file))
	require.NoError(t, os.WriteFile(cfg, out.Bytes(), 0o600))
	t.Logf("rewrote %s: %d lists changed", cfg, applied)
}

// listPath names one expectation list in the expectations file: a fixture and the key of the list.
type listPath struct {
	fixture string
	list    string
}

// actionKind is the edit an [action] makes to an expectation list.
type actionKind uint8

const (
	actionDelete actionKind = iota // remove the entry at index
	actionPatch                    // set withContinueOnErrors on the entry at index
	actionAdd                      // append a new entry
)

// action is one edit to an expectation list.
//
// index is the position of the entry in the list as the file holds it, before any edit.
// message carries the withContinueOnErrors flag for a patch, and the whole entry for an add.
type action struct {
	kind    actionKind
	index   int
	message ExpectedMessage
}

// diffExpectations compares the expectations of one list with the messages the validator produced,
// with ContinueOnErrors off (stop) and on (cont), and returns the actions that bring the list up to date.
//
// An expectation that matches no message is deleted. One that matches only with ContinueOnErrors on
// must set withContinueOnErrors, and one that matches with it off must not.
// A message no expectation matches is added.
func diffExpectations(expected []ExpectedMessage, stop, cont []string) []action {
	var plan []action
	covered := make(map[string]bool, len(cont))

	for i, e := range expected {
		var hitsStop, hitsCont bool
		for _, a := range stop {
			if matches(e, a) {
				hitsStop = true
			}
		}
		for _, a := range cont {
			if matches(e, a) {
				hitsCont = true
				covered[a] = true
			}
		}

		switch {
		case !hitsStop && !hitsCont:
			plan = append(plan, action{kind: actionDelete, index: i})
		case e.WithContinueOnErrors != !hitsStop:
			plan = append(plan, action{kind: actionPatch, index: i, message: ExpectedMessage{WithContinueOnErrors: !hitsStop}})
		}
	}

	for _, a := range cont {
		if covered[a] {
			continue
		}
		covered[a] = true // the validator may report the same message twice
		plan = append(plan, action{kind: actionAdd, message: ExpectedMessage{
			Message:              a,
			WithContinueOnErrors: !slices.Contains(stop, a),
		}})
	}

	return plan
}

// applyActions edits the expectation list held by entry.
//
// Patches go first, then deletes from the last index down, so that every index still names the entry
// it was computed for. Adds come last and append to the list.
func applyActions(t *testing.T, path listPath, entry *ast.MappingValueNode, decoded int, plan []action) {
	t.Helper()

	// A list the file leaves empty is written "[]", or not written at all.
	seq, isSeq := entry.Value.(*ast.SequenceNode)
	length := 0
	if isSeq {
		length = seq.Len()
	}
	require.EqualT(t, decoded, length, "%s/%s: node count and decoded count disagree", path.fixture, path.list)

	var deletes []int
	var adds []*ast.MappingNode
	for _, a := range plan {
		switch a.kind {
		case actionPatch:
			setContinueOnErrors(t, seq.Values[a.index], a.message.WithContinueOnErrors)
		case actionDelete:
			deletes = append(deletes, a.index)
		case actionAdd:
			adds = append(adds, messageNode(a.message))
		default:
			t.Fatalf("unknown action kind %d", a.kind)
		}
	}

	for _, idx := range slices.Backward(deletes) {
		if idx == 0 {
			// The parser gives the comment above the first entry to the sequence, not to the entry,
			// so Remove(0) would leave it above the next entry. Remove it as Remove does for the others.
			// TODO: drop once go-yaml attaches that comment to the entry, or documents the exception.
			if comment := seq.GetComment(); comment != nil {
				comment.Remove()
			}
		}
		require.NoError(t, seq.Remove(idx))
	}

	switch {
	case len(adds) > 0 && (!isSeq || seq.IsFlowStyle):
		// "[]" gains entries: write the list as a block instead.
		// The renderer lays a new sequence out from the tree, so its entries keep the block style.
		values := make([]ast.Node, 0, len(adds))
		for _, add := range adds {
			values = append(values, add)
		}
		require.NoError(t, entry.Replace(ast.Seq(values...)))
	case len(adds) > 0:
		// go-yaml v0.0.6 writes the lines after the first of a block mapping inserted into a sequence at column 0,
		// which turns its keys into keys of the root. A flow mapping is written on one line and placed right.
		// TODO: insert block mappings once go-yaml places them.
		values := make([]ast.Node, 0, len(adds))
		for _, add := range adds {
			add.SetIsFlowStyle(true)
			values = append(values, add)
		}
		require.NoError(t, seq.Insert(seq.Len(), values...))
	case isSeq && seq.Len() == 0 && !seq.IsFlowStyle:
		empty := ast.Seq()
		empty.SetIsFlowStyle(true)
		require.NoError(t, entry.Replace(empty))
	}
}

// setContinueOnErrors sets the withContinueOnErrors flag of one expectation entry,
// and adds the key where the entry does not write it.
func setContinueOnErrors(t *testing.T, item ast.Node, value bool) {
	t.Helper()

	if flag := ast.Lookup(item, "withContinueOnErrors"); flag != nil {
		require.NoError(t, flag.Replace(boolNode(value)))

		return
	}

	mapping, isMapping := item.(*ast.MappingNode)
	require.TrueT(t, isMapping, "an expectation entry is not a mapping: %s", item)
	mapping.Values = append(mapping.Values, ast.Entry("withContinueOnErrors", boolNode(value)))
}

func messageNode(m ExpectedMessage) *ast.MappingNode {
	return ast.Map(
		ast.Entry("message", singleQuoted(m.Message)),
		ast.Entry("withContinueOnErrors", boolNode(m.WithContinueOnErrors)),
		ast.Entry("isRegexp", boolNode(m.IsRegexp)),
	)
}

// singleQuoted builds a single-quoted string node, the style most messages of the file use.
//
// It replaces [ast.Text], which quotes for a block context only: go-yaml v0.0.6 then writes a message
// holding "{", "}" or "," plain inside a flow mapping, where those characters end the scalar.
func singleQuoted(value string) *ast.StringNode {
	tk := token.MakeSingleQuote(value, "'"+strings.ReplaceAll(value, "'", "''")+"'", token.Position{})

	return ast.String(&tk)
}

func boolNode(value bool) *ast.BoolNode {
	text := "false"
	if value {
		text = "true"
	}

	return ast.Bool(token.New(text, text, token.Position{}))
}

func runValidator(doc *loads.Document, continueOnErrors bool) ([]string, []string) {
	v := NewSpecValidator(doc.Schema(), strfmt.Default)
	v.SetContinueOnErrors(continueOnErrors)
	res, warn := v.Validate(doc)

	msgs := func(r *Result) []string {
		out := make([]string, 0, len(r.Errors))
		for _, e := range r.Errors {
			out = append(out, e.Error())
		}

		return out
	}

	return msgs(res), msgs(warn)
}

func matches(e ExpectedMessage, actual string) bool {
	if e.IsRegexp {
		ok, _ := regexp.MatchString(e.Message, actual)

		return ok
	}

	return strings.Contains(actual, e.Message)
}
