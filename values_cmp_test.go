// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func TestCmp(t *testing.T) {
	number := func(text string) *big.Int {
		n, ok := new(big.Int).SetString(text, 10)
		require.TrueT(t, ok)

		return n
	}
	// These two are the same float64.
	low, high := number("12345678901234567890"), number("12345678901234567891")

	assert.Nil(t, MaximumCmp("n", "query", low, high, true))
	assert.Nil(t, MaximumCmp("n", "query", high, high, false))
	assert.NotNil(t, MaximumCmp("n", "query", high, high, true))
	assert.NotNil(t, MaximumCmp("n", "query", high, low, false))

	assert.Nil(t, MinimumCmp("n", "query", high, low, true))
	assert.Nil(t, MinimumCmp("n", "query", low, low, false))
	assert.NotNil(t, MinimumCmp("n", "query", low, low, true))
	assert.NotNil(t, MinimumCmp("n", "query", low, high, false))

	assert.EqualError(t, MaximumCmp("n", "query", number("11"), number("10"), false), "n in query should be less than or equal to 10")
	assert.EqualError(t, MinimumCmp("n", "query", number("9"), number("10"), true), "n in query should be greater than 10")
}

// tens checks its last digit.
type tens string

func (n tens) IsMultipleOf(tens) bool { return strings.HasSuffix(string(n), "0") }

func TestIsMultipleOf(t *testing.T) {
	assert.Nil(t, IsMultipleOf[tens]("n", "query", "120", "10"))
	err := IsMultipleOf[tens]("n", "query", "123", "10")
	require.NotNil(t, err)
	assert.EqualT(t, "n in query should be a multiple of 10", err.Error())
}

// scaled is units / 10^scale: {15, 1} equals {150, 2}, which [reflect.DeepEqual] can't tell.
type scaled struct{ units, scale int }

func (n scaled) String() string { return fmt.Sprintf("%de-%d", n.units, n.scale) }

func (n scaled) Cmp(other scaled) int {
	for ; n.scale < other.scale; n.scale++ {
		n.units *= 10
	}
	for ; other.scale < n.scale; other.scale++ {
		other.units *= 10
	}

	return cmp.Compare(n.units, other.units)
}

func TestEnumFunc(t *testing.T) {
	enum := []scaled{{5, 1}, {15, 1}}
	assert.Nil(t, EnumFunc("n", "query", scaled{150, 2}, enum, scaled.Cmp))
	assert.NotNil(t, Enum("n", "query", scaled{150, 2}, enum))

	err := EnumFunc("n", "query", scaled{16, 1}, enum, scaled.Cmp)
	require.NotNil(t, err)
	assert.EqualT(t, "n in query should be one of [5e-1 15e-1]", err.Error())
	assert.NotNil(t, EnumFunc("n", "query", scaled{16, 1}, nil, scaled.Cmp))
}

func TestUniqueItemsFunc(t *testing.T) {
	for _, size := range []int{1, 2, 8, 9, 1000} {
		items := make([]scaled, 0, size+1)
		pointers := make([]*scaled, 0, size+2)
		for i := range size {
			items = append(items, scaled{units: size - i})
			pointers = append(pointers, &items[i])
		}
		before := slices.Clone(items)
		assert.Nil(t, UniqueItemsFunc("n", "query", items, scaled.Cmp))
		assert.Equal(t, before, items)
		assert.Nil(t, UniquePointerItemsFunc("n", "query", append(pointers, nil), scaled.Cmp))
		assert.NotNil(t, UniquePointerItemsFunc("n", "query", append(pointers, nil, nil), scaled.Cmp))

		duplicate := scaled{units: 10, scale: 1}
		assert.Nil(t, UniqueItems("n", "query", append(items, duplicate)))
		assert.NotNil(t, UniqueItemsFunc("n", "query", append(items, duplicate), scaled.Cmp))
		assert.NotNil(t, UniquePointerItemsFunc("n", "query", append(pointers, &duplicate), scaled.Cmp))
	}
	assert.Nil(t, UniqueItemsFunc("n", "query", nil, scaled.Cmp))
}
