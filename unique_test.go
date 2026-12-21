// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

type uniqueModel struct {
	Name   string
	Labels map[string]string
	Next   *uniqueModel
	hidden int
}

// padded appends distinct strings to a list of items, to get past the size of a small set.
func padded(items ...any) []any {
	for i := range 4 * smallUniqueSet {
		items = append(items, fmt.Sprintf("filler-%d", i))
	}

	return items
}

// words returns n distinct strings.
func words(n int) []string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("word-%d", i)
	}

	return items
}

// integers returns the integers from 1 to n.
func integers(n int) []int32 {
	items := make([]int32, n)
	for i := range items {
		items[i] = int32(i + 1)
	}

	return items
}

// nans returns n NaNs.
func nans(n int) []float64 {
	items := make([]float64, n)
	for i := range items {
		items[i] = math.NaN()
	}

	return items
}

// stringPointers returns n pointers to distinct strings.
func stringPointers(n int) []*string {
	items := make([]*string, n)
	for i := range items {
		item := fmt.Sprintf("word-%d", i)
		items[i] = &item
	}

	return items
}

// floatPointers returns n pointers to distinct numbers, then pointers to the extra values.
func floatPointers(n int, extra ...float64) []*float64 {
	items := make([]*float64, 0, n+len(extra))
	for i := range n {
		item := float64(i + 1)
		items = append(items, &item)
	}
	for _, value := range extra {
		item := value
		items = append(items, &item)
	}

	return items
}

type uniqueEnum string

type uniqueNode struct {
	Name        string
	Left, Right *uniqueNode
}

// sharedChain builds a chain of nodes where both children of a node point to the same node.
// Visiting every path of such a value costs 2^depth.
func sharedChain(depth int) *uniqueNode {
	node := &uniqueNode{Name: "leaf"}
	for range depth {
		node = &uniqueNode{Name: "node", Left: node, Right: node}
	}

	return node
}

func TestUniqueItems_DeepEquality(t *testing.T) {
	nan := math.NaN()
	negativeZero := math.Copysign(0, -1)
	withNaN := []float64{nan}
	now := time.Now()
	loop := &uniqueModel{Name: "loop"}
	loop.Next = loop
	otherLoop := &uniqueModel{Name: "loop"}
	otherLoop.Next = otherLoop
	// longLoop goes through two nodes before it closes: reflect.DeepEqual finds it equal to loop
	longLoop := &uniqueModel{Name: "loop"}
	longLoop.Next = &uniqueModel{Name: "loop", Next: longLoop}
	pointerToNaN := &nan
	inf := math.Inf(1)
	word := "word-3"
	enum := uniqueEnum("b")
	complexNaN := complex(nan, 1)
	pointerToComplexNaN := &complexNaN
	one, otherOne := 1, 1

	for name, tc := range map[string]struct {
		items     any
		duplicate bool
	}{
		"numbers":                           {padded(1.0, 2.0, 3.0), false},
		"repeated number":                   {padded(1.0, 2.0, 1.0), true},
		"repeated string":                   {padded("a", "b", "a"), true},
		"repeated filler":                   {padded("filler-3"), true},
		"repeated null":                     {padded(nil, nil), true},
		"values of different types":         {padded(1.0, "1", json.Number("1"), int64(1), int32(1), uint64(1), true, nil), false},
		"both zeros":                        {padded(0.0, negativeZero), true},
		"NaN differs from itself":           {padded(nan, nan), false},
		"same slice holding a NaN":          {padded(withNaN, withNaN), true},
		"equal slices holding a NaN":        {padded([]float64{nan}, []float64{nan}), false},
		"nil and empty slices":              {padded([]any(nil), []any{}), false},
		"nil and empty maps":                {padded(map[string]any(nil), map[string]any{}), false},
		"repeated empty slice":              {padded([]any{}, []any{}), true},
		"arrays in a different order":       {padded([]any{1.0, 2.0}, []any{2.0, 1.0}), false},
		"repeated array":                    {padded([]any{1.0, []any{"x"}}, []any{1.0, []any{"x"}}), true},
		"array and its prefix":              {padded([]any{1.0, 2.0}, []any{1.0}), false},
		"nested arrays":                     {padded([]any{[]any{1.0}, 2.0}, []any{[]any{1.0, 2.0}}), false},
		"objects with distinct values":      {padded(map[string]any{"a": 1.0, "b": 2.0}, map[string]any{"a": 2.0, "b": 1.0}), false},
		"objects with distinct keys":        {padded(map[string]any{"a": 1.0}, map[string]any{"b": 1.0}), false},
		"repeated object":                   {padded(map[string]any{"a": 1.0, "b": []any{nil}}, map[string]any{"b": []any{nil}, "a": 1.0}), true},
		"object and null property":          {padded(map[string]any{"a": nil}, map[string]any{}), false},
		"strings":                           {words(2 * smallUniqueSet), false},
		"repeated typed string":             {append(words(2*smallUniqueSet), "word-3"), true},
		"repeated enum":                     {[]uniqueEnum{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "a"}, true},
		"integers":                          {integers(2 * smallUniqueSet), false},
		"repeated integer":                  {append(integers(2*smallUniqueSet), 4), true},
		"typed NaNs":                        {nans(2 * smallUniqueSet), false},
		"typed zeros":                       {append(nans(2*smallUniqueSet), 0, negativeZero), true},
		"nested slices sharing a NaN":       {padded([]any{withNaN}, []any{withNaN}), true},
		"repeated pointer to NaN":           {padded(pointerToNaN, pointerToNaN), true},
		"pointers to distinct NaNs":         {padded(&[]float64{nan}[0], &[]float64{nan}[0]), false},
		"NaN in a struct value":             {padded(struct{ F float64 }{nan}, struct{ F float64 }{nan}), false},
		"nil pointers of one type":          {padded((*int)(nil), (*int)(nil)), true},
		"nil pointers of distinct types":    {padded((*int)(nil), (*string)(nil)), false},
		"nil pointer and nil interface":     {padded((*int)(nil), nil), false},
		"strings of distinct types":         {padded(uniqueEnum("a"), "a", json.Number("a")), false},
		"maps with distinct pointer keys":   {padded(map[*int]int{&one: 1}, map[*int]int{&otherOne: 1}), false},
		"maps with the same pointer key":    {padded(map[*int]int{&one: 1}, map[*int]int{&one: 1}), true},
		"repeated array of maps":            {padded([2]map[string]int{{"a": 1}, nil}, [2]map[string]int{{"a": 1}, nil}), true},
		"pointers to strings":               {stringPointers(2 * smallUniqueSet), false},
		"pointers to equal strings":         {append(stringPointers(2*smallUniqueSet), &word), true},
		"repeated nil string pointer":       {append(stringPointers(2*smallUniqueSet), nil, nil), true},
		"one nil string pointer":            {append(stringPointers(2*smallUniqueSet), nil), false},
		"pointers to equal enums":           {[]*uniqueEnum{new(uniqueEnum("a")), &enum, new(uniqueEnum("c")), new(uniqueEnum("d")), new(uniqueEnum("e")), new(uniqueEnum("b"))}, true},
		"pointers to equal integers":        {[]*int64{new(int64(1)), new(int64(2)), new(int64(3)), new(int64(4)), new(int64(5)), new(int64(3))}, true},
		"pointers to equal booleans":        {[]*bool{new(true), new(false), nil, new(true), nil, nil}, true},
		"pointers to both zeros":            {floatPointers(2*smallUniqueSet, 0, negativeZero), true},
		"pointers to distinct typed NaNs":   {floatPointers(2*smallUniqueSet, nan, nan), false},
		"repeated pointer to typed NaN":     {append(floatPointers(2*smallUniqueSet), pointerToNaN, pointerToNaN), true},
		"repeated pointer to complex NaN":   {[]*complex128{pointerToComplexNaN, new(complex(1, 1)), new(complexNaN), new(complex(2, 1)), new(complexNaN), pointerToComplexNaN}, true},
		"pointers to distinct complex NaNs": {[]*complex128{pointerToComplexNaN, new(complex(1, 1)), new(complexNaN), new(complex(2, 1)), new(complexNaN), new(complex(3, 1))}, false},
		"pointers to pointers":              {[]**string{new(&word), new(new("a")), new(new("b")), new(new("c")), new(new("d")), new(new("word-3"))}, true},
		"infinities":                        {padded(inf, -inf), false},
		"repeated infinity":                 {padded(inf, inf), true},
		"typed infinities":                  {append(nans(2*smallUniqueSet), inf, -inf), false},
		"repeated typed infinity":           {append(nans(2*smallUniqueSet), -inf, -inf), true},
		"pointers to infinities":            {floatPointers(2*smallUniqueSet, inf, -inf), false},
		"pointers to equal infinities":      {floatPointers(2*smallUniqueSet, inf, inf), true},
		"repeated complex infinity":         {padded(complex(inf, 0), complex(inf, 0)), true},
		"complex infinities":                {padded(complex(inf, 0), complex(-inf, 0), complex(0, inf)), false},
		"infinities in arrays":              {padded([]any{inf}, []any{-inf}, []any{inf}), true},
		"loops of distinct lengths":         {padded(loop, longLoop), true},
		"repeated shared chain":             {padded(sharedChain(40), sharedChain(40)), true},
		"distinct shared chains":            {padded(sharedChain(40), sharedChain(41)), false},
		"repeated byte slice":               {padded([]byte("abc"), []byte("abc")), true},
		"repeated array value":              {padded([2]string{"a", "b"}, [2]string{"a", "b"}), true},
		"repeated complex number":           {padded(complex(1, negativeZero), complex(1, 0)), true},
		"repeated time":                     {padded(now, now), true},
		"repeated formatted time":           {padded(strfmt.DateTime(now), strfmt.DateTime(now)), true},
		"distinct times":                    {padded(now, now.Add(time.Nanosecond)), false},
		"repeated model":                    {padded(&uniqueModel{Name: "a", hidden: 1}, &uniqueModel{Name: "a", hidden: 1}), true},
		"models with a distinct field":      {padded(&uniqueModel{Name: "a", hidden: 1}, &uniqueModel{Name: "a", hidden: 2}), false},
		"repeated nested model":             {padded(&uniqueModel{Next: &uniqueModel{Name: "a"}}, &uniqueModel{Next: &uniqueModel{Name: "a"}}), true},
		"model and pointer to nothing":      {padded(&uniqueModel{}, (*uniqueModel)(nil)), false},
		"repeated model with labels":        {padded(uniqueModel{Labels: map[string]string{"a": "b"}}, uniqueModel{Labels: map[string]string{"a": "b"}}), true},
		"repeated model in a loop":          {padded(loop, otherLoop), true},
		"distinct models in a loop":         {padded(loop, &uniqueModel{Name: "other", Next: loop}), false},
		"functions":                         {padded(time.Now, time.Now), false},
		"repeated function-less struct":     {padded(struct{ F func() }{}, struct{ F func() }{}), true},
	} {
		t.Run(name, func(t *testing.T) {
			slice := reflect.ValueOf(tc.items)
			require.Greater(t, slice.Len(), smallUniqueSet)

			assert.Equal(t, tc.duplicate, hasDuplicatePair(itemSet{slice: slice}), "comparing every pair")
			assert.Equal(t, tc.duplicate, hasDuplicateHash(itemSet{slice: slice}), "comparing by hash")
			assert.Equal(t, tc.duplicate, hasDuplicateItems(slice), "comparing by key or hash")

			err := UniqueItems("test", "body", tc.items)
			if tc.duplicate {
				require.Error(t, err)
			} else {
				require.Nil(t, err)
			}
		})
	}
}

// randomJSON builds a small JSON value. Values are drawn from a narrow range, so that they often repeat:
// scalars take one of span values, and the items of arrays and objects one of a few.
func randomJSON(rnd *rand.Rand, depth, span int) any {
	const nested = 3

	if depth > 0 && rnd.IntN(4) == 0 {
		if rnd.IntN(2) == 0 {
			items := make([]any, rnd.IntN(nested))
			for i := range items {
				items[i] = randomJSON(rnd, depth-1, nested)
			}

			return items
		}

		object := make(map[string]any)
		for range rnd.IntN(nested) {
			object[strconv.Itoa(rnd.IntN(nested))] = randomJSON(rnd, depth-1, nested)
		}

		return object
	}

	switch kind := rnd.IntN(100); {
	case kind == 0:
		return nil
	case kind == 1:
		return rnd.IntN(2) == 0
	case kind < 35:
		return float64(rnd.IntN(span))
	case kind < 50:
		return json.Number(strconv.Itoa(rnd.IntN(span)))
	default:
		return strconv.Itoa(rnd.IntN(span))
	}
}

func TestUniqueItems_RandomValues(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a repeatable sequence is what this test wants
	var duplicates int

	const rounds = 5000
	for range rounds {
		items := make([]any, smallUniqueSet+1+rnd.IntN(12))
		for i := range items {
			items[i] = randomJSON(rnd, 3, 120)
		}

		slice := reflect.ValueOf(items)
		expected := hasDuplicatePair(itemSet{slice: slice})
		if expected {
			duplicates++
		}
		require.Equalf(t, expected, hasDuplicateItems(slice), "items: %#v", items)
		require.Equalf(t, expected, hasDuplicateHash(itemSet{slice: slice}), "items: %#v", items)
	}

	// both outcomes must be well represented
	assert.Greater(t, duplicates, rounds/5)
	assert.Less(t, duplicates, rounds-rounds/5)
}

// TestUniqueItems_LargeArray checks arrays that are far too large to compare every pair of items:
// at this size, that takes minutes.
func TestUniqueItems_LargeArray(t *testing.T) {
	const size = 200_000

	t.Run("numbers", func(t *testing.T) {
		items := make([]any, size)
		for i := range items {
			items[i] = float64(i)
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = items[0]
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("NaNs", func(t *testing.T) {
		require.Nil(t, UniqueItems("test", "body", nans(size)))

		items := make([]any, size)
		for i := range items {
			items[i] = math.NaN()
		}
		require.Nil(t, UniqueItems("test", "body", items))
	})

	t.Run("NaNs in arrays", func(t *testing.T) {
		items := make([]any, size)
		for i := range items {
			items[i] = []any{math.NaN()}
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = items[0]
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("shared subtrees", func(t *testing.T) {
		chain := sharedChain(40)
		items := make([]*uniqueNode, size)
		for i := range items {
			items[i] = &uniqueNode{Name: strconv.Itoa(i), Left: chain, Right: chain}
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = &uniqueNode{Name: "0", Left: sharedChain(40), Right: chain}
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("times in a named zone", func(t *testing.T) {
		zone, err := time.LoadLocation("Europe/Paris")
		if err != nil {
			t.Skipf("no time zone database: %v", err)
		}

		items := make([]time.Time, size)
		for i := range items {
			items[i] = time.Unix(int64(i), 0).In(zone)
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = items[0]
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("a few items in a loop", func(t *testing.T) {
		items := make([]*uniqueModel, size)
		for i := range items {
			items[i] = &uniqueModel{Name: strconv.Itoa(i)}
		}
		for i := range 10 {
			items[i].Next = items[i]
		}
		require.Nil(t, UniqueItems("test", "body", items))

		loop := &uniqueModel{Name: "3"}
		loop.Next = loop
		items[size-1] = loop
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("pointers to strings", func(t *testing.T) {
		items := stringPointers(size)
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = new(*items[0])
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("pointers to NaNs", func(t *testing.T) {
		items := floatPointers(0, nans(size)...)
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = items[0]
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("strings", func(t *testing.T) {
		items := make([]string, size)
		for i := range items {
			items[i] = fmt.Sprintf("%x", i)
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = items[0]
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("objects", func(t *testing.T) {
		items := make([]any, size)
		for i := range items {
			items[i] = map[string]any{"id": float64(i), "tags": []any{"a", "b"}}
		}
		require.Nil(t, UniqueItems("test", "body", items))

		items[size-1] = map[string]any{"tags": []any{"a", "b"}, "id": float64(0)}
		require.Error(t, UniqueItems("test", "body", items))
	})

	t.Run("through a schema", func(t *testing.T) {
		schema := new(spec.Schema)
		require.NoError(t, json.Unmarshal([]byte(`{"type": "array", "uniqueItems": true, "items": {"type": "number"}}`), schema))

		items := make([]any, size)
		for i := range items {
			items[i] = float64(i)
		}
		require.NoError(t, AgainstSchema(schema, items, strfmt.Default))

		items[size-1] = items[0]
		require.Error(t, AgainstSchema(schema, items, strfmt.Default))
	})
}

func Benchmark_UniqueItems(b *testing.B) {
	for _, size := range []int{4, 8, 16, 64, 1024} {
		stringItems := make([]string, size)
		objects := make([]any, size)
		pointers := make([]*string, size)
		for i := range size {
			stringItems[i] = fmt.Sprintf("item-%d", i)
			objects[i] = map[string]any{"id": float64(i), "name": stringItems[i]}
			pointers[i] = &stringItems[i]
		}

		b.Run(fmt.Sprintf("pointers/%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := UniqueItems("test", "body", pointers); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(fmt.Sprintf("strings/%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := UniqueItems("test", "body", stringItems); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(fmt.Sprintf("objects/%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := UniqueItems("test", "body", objects); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestUniqueItems_SmallSets(t *testing.T) {
	nan := math.NaN()
	pointerToNaN := &nan
	inf := math.Inf(1)

	for name, tc := range map[string]struct {
		items     any
		duplicate bool
	}{
		"repeated string":               {[]string{"a", "b", "a"}, true},
		"NaNs":                          {[]float64{nan, nan}, false},
		"both zeros":                    {[]float64{0, math.Copysign(0, -1)}, true},
		"repeated nil pointer":          {[]*string{nil, new("a"), nil}, true},
		"pointers to equal strings":     {[]*string{new("a"), new("a")}, true},
		"repeated pointer to NaN":       {[]*float64{pointerToNaN, new(1.0), pointerToNaN}, true},
		"pointers to distinct NaNs":     {[]*float64{pointerToNaN, new(nan)}, false},
		"repeated object":               {[]any{map[string]any{"a": 1.0}, map[string]any{"a": 1.0}}, true},
		"infinities":                    {[]float64{inf, -inf}, false},
		"repeated infinity":             {[]float64{inf, 1, inf}, true},
		"pointers to equal infinities":  {[]*float64{new(-inf), new(inf), new(-inf)}, true},
		"empty":                         {[]string{}, false},
		"strings of distinct types":     {[]any{"a", uniqueEnum("a")}, false},
		"repeated pointer to a pointer": {[]**string{new(new("a")), new(new("a"))}, true},
	} {
		t.Run(name, func(t *testing.T) {
			slice := reflect.ValueOf(tc.items)
			require.LessOrEqual(t, slice.Len(), smallUniqueSet)

			assert.Equal(t, tc.duplicate, hasDuplicatePair(itemSet{slice: slice}), "comparing every pair")
			assert.Equal(t, tc.duplicate, hasDuplicateItems(slice), "comparing by key or hash")
		})
	}
}
