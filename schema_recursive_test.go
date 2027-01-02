// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// maxWalk is enough edges to go around the two crossing cycles, one after the other: 4 edges, then 3.
const maxWalk = 7

// schemaGraph describes definitions that refer to one another: node -> edge -> node.
type schemaGraph map[string]map[string]string

// recursiveGraphs holds definitions with several cycles.
//
// The first three come from the tests of go-openapi/spec: shared-node-cycles.json, circular-minimal.json and multi-entry-cycles.
func recursiveGraphs() map[string]schemaGraph {
	return map[string]schemaGraph{
		"two cycles sharing a node": {
			"person":   {"manager": "employee", "team": "team"},
			"employee": {"reportsTo": "person"},
			"team":     {"lead": "person"},
		},
		"two cycles crossing each other": {
			"node0": {"p00": "node1", "p01": "node3"},
			"node1": {"p1": "node2"},
			"node2": {"p2": "node0"},
			"node3": {"p3": "node1"},
		},
		"three cycles with several entries": {
			"a": {"toB": "b", "toC": "c"},
			"b": {"backToA": "a"},
			"c": {"backToA": "a", "alsoB": "b"},
		},
		"a self-reference inside a cycle": {
			"a": {"next": "b"},
			"b": {"self": "b", "back": "a"},
		},
	}
}

// edgeStyle is a way to refer to another definition.
type edgeStyle struct {
	schema func(ref string) string // the schema of the property that holds the $ref
	wrap   func(value any) any     // the data of an edge
	index  string                  // what wrap adds to the location of the data
}

func edgeStyles() map[string]edgeStyle {
	plain := func(value any) any { return value }

	return map[string]edgeStyle{
		"$ref":  {schema: func(ref string) string { return `{"$ref": "` + ref + `"}` }, wrap: plain},
		"allOf": {schema: func(ref string) string { return `{"allOf": [{"$ref": "` + ref + `"}]}` }, wrap: plain},
		"items": {
			schema: func(ref string) string { return `{"type": "array", "items": {"$ref": "` + ref + `"}}` },
			wrap:   func(value any) any { return []any{value} },
			index:  "/0",
		},
		"additionalProperties": {
			schema: func(ref string) string {
				return `{"type": "object", "additionalProperties": {"$ref": "` + ref + `"}}`
			},
			wrap:  func(value any) any { return map[string]any{"key": value} },
			index: "/key",
		},
	}
}

// mark names a property that only one definition declares:
// a wrong value there gives an error only if the $ref leads to the right definition.
func mark(node string) string {
	return "is_" + node
}

// definitions builds the definitions of the graph, with one property per edge.
func (g schemaGraph) definitions(style edgeStyle) string {
	definitions := make([]string, 0, len(g))
	for _, node := range slices.Sorted(maps.Keys(g)) {
		properties := []string{`"` + mark(node) + `": {"type": "integer"}`}
		for _, edge := range slices.Sorted(maps.Keys(g[node])) {
			properties = append(properties, `"`+edge+`": `+style.schema("#/definitions/"+g[node][edge]))
		}
		definitions = append(definitions, `"`+node+`": {"type": "object", "properties": {`+strings.Join(properties, ", ")+`}}`)
	}

	return "{" + strings.Join(definitions, ", ") + "}"
}

// recursiveValue is some data that follows a walk in the graph, and the location of the mark at the end.
type recursiveValue struct {
	data     any
	location string
}

// values builds a value for each walk of at most maxWalk edges, starting from a node.
// Every definition on the way gets a valid mark, except the last one, which gets the given mark.
func (g schemaGraph) values(style edgeStyle, start string, lastMark any) []recursiveValue {
	return g.walk(style, start, lastMark, maxWalk)
}

func (g schemaGraph) walk(style edgeStyle, node string, lastMark any, edges int) []recursiveValue {
	values := []recursiveValue{{data: map[string]any{mark(node): lastMark}, location: "/" + mark(node)}}
	if edges == 0 {
		return values
	}

	for _, edge := range slices.Sorted(maps.Keys(g[node])) {
		for _, next := range g.walk(style, g[node][edge], lastMark, edges-1) {
			values = append(values, recursiveValue{
				data:     map[string]any{mark(node): 1, edge: style.wrap(next.data)},
				location: "/" + edge + style.index + next.location,
			})
		}
	}

	return values
}

// errorLocations leaves out the error that sums up each failed allOf.
func errorLocations(res *Result) []string {
	located := res.LocatedErrors()
	locations := make([]string, 0, len(located))
	for _, err := range located {
		if strings.Contains(err.Err.Error(), "(allOf)") {
			continue
		}
		locations = append(locations, err.Pointer)
	}

	return locations
}

// Every $ref left by a recursive schema leads to the right definition, however deep the data.
func TestSchemaValidator_RecursiveDefinitions(t *testing.T) {
	t.Parallel()

	for graphName, graph := range recursiveGraphs() {
		for styleName, style := range edgeStyles() {
			t.Run(graphName+"/"+styleName, func(t *testing.T) {
				t.Parallel()

				original := new(spec.Swagger)
				require.NoError(t, json.Unmarshal([]byte(enumDoc(graph.definitions(style))), original))
				expanded := new(spec.Swagger)
				require.NoError(t, json.Unmarshal([]byte(enumDoc(graph.definitions(style))), expanded))
				require.NoError(t, spec.ExpandSpec(expanded, nil))

				for rootName, root := range map[string]*spec.Swagger{"original": original, "expanded": expanded} {
					for _, start := range slices.Sorted(maps.Keys(graph)) {
						schema := root.Definitions[start]
						shared := NewSchemaValidator(&schema, root, "", strfmt.Default)

						for _, value := range graph.values(style, start, 1) {
							require.Empty(t, shared.Validate(value.data).Errors, "%s %s: %s", rootName, start, value.location)
						}
						for _, value := range graph.values(style, start, "wrong") {
							require.Equal(t, []string{value.location}, errorLocations(shared.Validate(value.data)), "%s %s", rootName, start)
						}
					}
				}
			})
		}
	}
}

// Same as above with AgainstSchema, which recycles its validators: the root document is the schema itself.
func TestAgainstSchema_RecursiveDefinitions(t *testing.T) {
	t.Parallel()

	for graphName, graph := range recursiveGraphs() {
		t.Run(graphName, func(t *testing.T) {
			t.Parallel()

			style := edgeStyles()["items"]
			for _, start := range slices.Sorted(maps.Keys(graph)) {
				schema := new(spec.Schema)
				require.NoError(t, json.Unmarshal(
					[]byte(`{"$ref": "#/definitions/`+start+`", "definitions": `+graph.definitions(style)+`}`), schema))

				for _, value := range graph.values(style, start, 1) {
					require.NoError(t, AgainstSchema(schema, value.data, strfmt.Default), value.location)
				}
				for _, value := range graph.values(style, start, "wrong") {
					err := AgainstSchema(schema, value.data, strfmt.Default)
					require.ErrorContains(t, err, strings.ReplaceAll(strings.TrimPrefix(value.location, "/"), "/", ".")+" in body must be of type integer")
				}
			}
		})
	}
}

// The cycles are in another file: the default value of each entry holds the data of all the walks.
func TestSpec_RecursiveDefinitionsInAnotherFile(t *testing.T) {
	t.Parallel()

	for graphName, graph := range recursiveGraphs() {
		for styleName, style := range edgeStyles() {
			t.Run(graphName+"/"+styleName, func(t *testing.T) {
				t.Parallel()

				for lastMark, isValid := range map[any]bool{1: true, "wrong": false} {
					entries := make([]string, 0, len(graph))
					var want []string
					for _, start := range slices.Sorted(maps.Keys(graph)) {
						values := graph.values(style, start, lastMark)
						data := make([]any, 0, len(values))
						for i, value := range values {
							data = append(data, value.data)
							if !isValid {
								want = append(want, "/definitions/entry_"+start+"/default/"+strconv.Itoa(i)+value.location)
							}
						}
						jazon, err := json.Marshal(data)
						require.NoError(t, err)
						entries = append(entries, `"entry_`+start+`": {"type": "array",
							"items": {"$ref": "remote.json#/definitions/`+start+`"}, "default": `+string(jazon)+`}`)
					}

					dir := t.TempDir()
					specPath := filepath.Join(dir, "spec.json")
					require.NoError(t, os.WriteFile(specPath, []byte(enumDoc("{"+strings.Join(entries, ", ")+"}")), 0o600))
					require.NoError(t, os.WriteFile(filepath.Join(dir, "remote.json"),
						[]byte(`{"definitions": `+graph.definitions(style)+`}`), 0o600))

					doc, err := loads.Spec(specPath)
					require.NoError(t, err)
					res, _ := NewSpecValidator(doc.Schema(), strfmt.Default).Validate(doc)
					assert.ElementsMatch(t, want, errorLocations(res))
				}
			})
		}
	}
}

// The cycles are in another file, and the current directory is not the one of the spec.
func TestWithRelativeBase_RecursiveDefinitions(t *testing.T) {
	t.Parallel()

	for graphName, graph := range recursiveGraphs() {
		for styleName, style := range edgeStyles() {
			t.Run(graphName+"/"+styleName, func(t *testing.T) {
				t.Parallel()

				entries := make([]string, 0, len(graph))
				for _, start := range slices.Sorted(maps.Keys(graph)) {
					entries = append(entries, `"`+start+`": {"$ref": "remote.json#/definitions/`+start+`"}`)
				}
				dir := t.TempDir()
				specPath := filepath.Join(dir, "spec.json")
				require.NoError(t, os.WriteFile(specPath, []byte(enumDoc("{"+strings.Join(entries, ", ")+"}")), 0o600))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "remote.json"),
					[]byte(`{"definitions": `+graph.definitions(style)+`}`), 0o600))

				original, err := loads.Spec(specPath)
				require.NoError(t, err)
				expanded, err := original.Expanded()
				require.NoError(t, err)

				for rootName, root := range map[string]*spec.Swagger{"original": original.Spec(), "expanded": expanded.Spec()} {
					for _, start := range slices.Sorted(maps.Keys(graph)) {
						schema := root.Definitions[start]
						shared := NewSchemaValidator(&schema, root, "", strfmt.Default, WithRelativeBase(specPath))

						for _, value := range graph.values(style, start, 1) {
							require.Empty(t, shared.Validate(value.data).Errors, "%s %s: %s", rootName, start, value.location)
						}
						for _, value := range graph.values(style, start, "wrong") {
							require.Equal(t, []string{value.location}, errorLocations(shared.Validate(value.data)), "%s %s", rootName, start)
						}
					}
				}
			})
		}
	}
}
