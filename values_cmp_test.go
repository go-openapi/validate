// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"math/big"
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
