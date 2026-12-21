// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

// checkScalars checks a slice of scalars with UniqueScalarItems, and checks that UniqueItems agrees.
func checkScalars[T Scalar](t *testing.T, items []T, duplicate bool) {
	t.Helper()

	assert.Equal(t, duplicate, UniqueScalarItems("test", "body", items) != nil, "UniqueScalarItems")
	assert.Equal(t, duplicate, UniqueItems("test", "body", items) != nil, "UniqueItems")
}

// checkScalarPointers checks a slice of pointers to scalars with UniqueScalarPointerItems,
// and checks that UniqueItems agrees.
func checkScalarPointers[T Scalar](t *testing.T, items []*T, duplicate bool) {
	t.Helper()

	assert.Equal(t, duplicate, UniqueScalarPointerItems("test", "body", items) != nil, "UniqueScalarPointerItems")
	assert.Equal(t, duplicate, UniqueItems("test", "body", items) != nil, "UniqueItems")
}

func TestUniqueScalarItems(t *testing.T) {
	inf := math.Inf(1)
	negativeZero := math.Copysign(0, -1)
	large := 2 * smallScalarSet

	for name, check := range map[string]func(*testing.T){
		"nil slice":               func(t *testing.T) { checkScalars(t, []string(nil), false) },
		"empty slice":             func(t *testing.T) { checkScalars(t, []int{}, false) },
		"strings":                 func(t *testing.T) { checkScalars(t, words(large), false) },
		"repeated string":         func(t *testing.T) { checkScalars(t, append(words(large), "word-0"), true) },
		"few strings":             func(t *testing.T) { checkScalars(t, []string{"a", "b"}, false) },
		"few repeated strings":    func(t *testing.T) { checkScalars(t, []string{"a", "b", "a"}, true) },
		"repeated enum":           func(t *testing.T) { checkScalars(t, []uniqueEnum{"a", "b", "a"}, true) },
		"repeated UUID":           func(t *testing.T) { checkScalars(t, []strfmt.UUID{"a", "b", "c", "d", "e", "f", "a"}, true) },
		"booleans":                func(t *testing.T) { checkScalars(t, []bool{true, false}, false) },
		"repeated boolean":        func(t *testing.T) { checkScalars(t, []bool{true, false, true}, true) },
		"integers":                func(t *testing.T) { checkScalars(t, integers(large), false) },
		"repeated integer":        func(t *testing.T) { checkScalars(t, append(integers(large), 7), true) },
		"repeated int8":           func(t *testing.T) { checkScalars(t, []int8{-1, 0, 1, 2, 3, 4, -1}, true) },
		"repeated uint64":         func(t *testing.T) { checkScalars(t, []uint64{math.MaxUint64, 0, math.MaxUint64}, true) },
		"few NaNs":                func(t *testing.T) { checkScalars(t, []float64{math.NaN(), math.NaN()}, false) },
		"NaNs":                    func(t *testing.T) { checkScalars(t, nans(large), false) },
		"float32 NaNs":            func(t *testing.T) { checkScalars(t, []float32{float32(math.NaN()), float32(math.NaN())}, false) },
		"few zeros":               func(t *testing.T) { checkScalars(t, []float64{0, negativeZero}, true) },
		"zeros":                   func(t *testing.T) { checkScalars(t, append(nans(large), 0, negativeZero), true) },
		"few infinities":          func(t *testing.T) { checkScalars(t, []float64{inf, -inf}, false) },
		"infinities":              func(t *testing.T) { checkScalars(t, append(nans(large), inf, -inf), false) },
		"repeated infinity":       func(t *testing.T) { checkScalars(t, append(nans(large), -inf, -inf), true) },
		"few repeated infinities": func(t *testing.T) { checkScalars(t, []float32{float32(inf), 1, float32(inf)}, true) },
		"float32 zeros":           func(t *testing.T) { checkScalars(t, []float32{0, float32(negativeZero)}, true) },
		"named floats":            func(t *testing.T) { checkScalars(t, []uniqueFloat{1, 2, 3, 4, 5, 6, 1}, true) },
		"named floats holding NaNs": func(t *testing.T) {
			checkScalars(t, []uniqueFloat{uniqueFloat(math.NaN()), uniqueFloat(math.NaN())}, false)
		},
	} {
		t.Run(name, check)
	}
}

type uniqueFloat float64

func TestUniqueScalarPointerItems(t *testing.T) {
	nan := math.NaN()
	pointerToNaN := &nan
	inf := math.Inf(1)
	large := 2 * smallScalarSet

	for name, check := range map[string]func(*testing.T){
		"nil slice":                 func(t *testing.T) { checkScalarPointers(t, []*string(nil), false) },
		"one nil pointer":           func(t *testing.T) { checkScalarPointers(t, []*string{nil, new("a")}, false) },
		"repeated nil pointer":      func(t *testing.T) { checkScalarPointers(t, []*string{nil, new("a"), nil}, true) },
		"many nil pointers":         func(t *testing.T) { checkScalarPointers(t, append(stringPointers(large), nil, nil), true) },
		"pointers to strings":       func(t *testing.T) { checkScalarPointers(t, stringPointers(large), false) },
		"pointers to equal strings": func(t *testing.T) { checkScalarPointers(t, append(stringPointers(large), new("word-0")), true) },
		"few equal strings":         func(t *testing.T) { checkScalarPointers(t, []*string{new("a"), new("a")}, true) },
		"pointers to equal enums": func(t *testing.T) {
			checkScalarPointers(t, []*uniqueEnum{new(uniqueEnum("a")), new(uniqueEnum("a"))}, true)
		},
		"pointers to equal integers": func(t *testing.T) {
			checkScalarPointers(t, []*int64{new(int64(1)), new(int64(2)), new(int64(1))}, true)
		},
		"pointers to booleans":    func(t *testing.T) { checkScalarPointers(t, []*bool{new(true), new(false), nil}, false) },
		"repeated pointer to NaN": func(t *testing.T) { checkScalarPointers(t, []*float64{pointerToNaN, new(1.0), pointerToNaN}, true) },
		"many pointers, one NaN": func(t *testing.T) {
			checkScalarPointers(t, append(floatPointers(large), pointerToNaN, pointerToNaN), true)
		},
		"pointers to distinct NaNs":      func(t *testing.T) { checkScalarPointers(t, []*float64{pointerToNaN, new(nan)}, false) },
		"many pointers to distinct NaNs": func(t *testing.T) { checkScalarPointers(t, floatPointers(large, nan, nan), false) },
		"pointers to float32 NaN": func(t *testing.T) {
			nan32 := float32(nan)
			checkScalarPointers(t, []*float32{&nan32, new(nan32), &nan32}, true)
		},
		"pointers to zeros":            func(t *testing.T) { checkScalarPointers(t, floatPointers(large, 0, math.Copysign(0, -1)), true) },
		"pointers to infinities":       func(t *testing.T) { checkScalarPointers(t, floatPointers(large, inf, -inf), false) },
		"pointers to equal infinities": func(t *testing.T) { checkScalarPointers(t, []*float64{new(inf), new(-inf), new(inf)}, true) },
	} {
		t.Run(name, check)
	}
}

// TestUniqueScalarItems_RandomValues checks the typed functions against UniqueItems on random slices.
//
// Slices go up to 4 times the size of a small set, so both the pairwise and the map paths run.
// Values are drawn so that about half the slices hold a duplicate: integers from a range of 2048,
// floats and pointers mostly NaN (a NaN never repeats) with other values from time to time.
func TestUniqueScalarItems_RandomValues(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // a repeatable sequence is what this test wants
	nan := math.NaN()
	floats := []float64{0, math.Copysign(0, -1), 1, -1, math.Inf(1), math.Inf(-1), nan}
	randomFloat := func() float64 {
		if rnd.IntN(16) > 0 {
			return nan
		}

		return floats[rnd.IntN(len(floats))]
	}

	const rounds = 2000
	duplicates := make(map[string]int)
	agree := func(kind string, typed, untyped bool, items any) {
		if typed {
			duplicates[kind]++
		}
		require.Equalf(t, untyped, typed, "%s: %#v", kind, items)
	}

	for range rounds {
		size := rnd.IntN(4 * smallScalarSet)

		integers := make([]int16, size)
		for i := range integers {
			integers[i] = int16(rnd.IntN(2048)) //nolint:gosec // the range fits in an int16
		}
		agree("integers", UniqueScalarItems("test", "body", integers) != nil, UniqueItems("test", "body", integers) != nil, integers)

		numbers := make([]float64, size)
		for i := range numbers {
			numbers[i] = randomFloat()
		}
		agree("floats", UniqueScalarItems("test", "body", numbers) != nil, UniqueItems("test", "body", numbers) != nil, numbers)

		// pointers are mostly new: some are shared from a small pool, some are nil
		pool := floatPointers(0, floats...)
		pointers := make([]*float64, size)
		for i := range pointers {
			switch choice := rnd.IntN(64); {
			case choice < len(pool):
				pointers[i] = pool[choice]
			case choice == len(pool):
				pointers[i] = nil
			default:
				pointers[i] = new(randomFloat())
			}
		}
		agree("pointers", UniqueScalarPointerItems("test", "body", pointers) != nil, UniqueItems("test", "body", pointers) != nil, pointers)
	}

	// both outcomes must be well represented for every kind
	for _, kind := range []string{"integers", "floats", "pointers"} {
		assert.Greaterf(t, duplicates[kind], rounds/5, "%s: too few duplicates", kind)
		assert.Lessf(t, duplicates[kind], rounds-rounds/5, "%s: too many duplicates", kind)
	}
}

func Benchmark_UniqueScalarItems(b *testing.B) {
	for _, size := range []int{4, 16, 32, 64, 1024} {
		uuids := make([]strfmt.UUID, size)
		pointers := make([]*int64, size)
		for i := range size {
			uuids[i] = strfmt.UUID(fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
			pointers[i] = new(int64(i))
		}

		bench := func(name string, check func() bool) {
			b.Run(fmt.Sprintf("%s/%d", name, size), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if check() {
						b.Fatal("unexpected duplicate")
					}
				}
			})
		}

		bench("UUIDs/typed", func() bool { return UniqueScalarItems("test", "body", uuids) != nil })
		bench("UUIDs/untyped", func() bool { return UniqueItems("test", "body", uuids) != nil })
		bench("pointers/typed", func() bool { return UniqueScalarPointerItems("test", "body", pointers) != nil })
		bench("pointers/untyped", func() bool { return UniqueItems("test", "body", pointers) != nil })
	}
}
