// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"math"
	"strconv"

	"github.com/go-openapi/errors"
)

// Comparable is a number that compares to another one with a Cmp method, e.g. *[math/big.Int].
//
// Cmp returns a negative value, zero or a positive value, like [cmp.Compare].
// String returns the number in decimal notation.
type Comparable[T any] interface {
	Cmp(other T) int
	String() string
}

// MaximumCmp validates if a number is smaller than a given maximum.
//
// The comparison is exact.
// The error message shows the maximum as a float64, which holds 15 to 17 significant digits.
func MaximumCmp[T Comparable[T]](path, in string, data, maximum T, exclusive bool) *errors.Validation {
	if c := data.Cmp(maximum); c > 0 || (exclusive && c == 0) {
		return errors.ExceedsMaximum(path, in, displayedBound(maximum), exclusive, data)
	}

	return nil
}

// MinimumCmp validates if a number is greater than a given minimum.
//
// The comparison is exact.
// The error message shows the minimum as a float64, which holds 15 to 17 significant digits.
func MinimumCmp[T Comparable[T]](path, in string, data, minimum T, exclusive bool) *errors.Validation {
	if c := data.Cmp(minimum); c < 0 || (exclusive && c == 0) {
		return errors.ExceedsMinimum(path, in, displayedBound(minimum), exclusive, data)
	}

	return nil
}

// Divisible is a number that checks if it is a multiple of another one, e.g. [github.com/go-openapi/strfmt.BigInt].
//
// IsMultipleOf returns false when the factor is 0.
type Divisible[T any] interface {
	IsMultipleOf(factor T) bool
}

// IsMultipleOf validates if a number is a multiple of the factor, which must be positive.
//
// Unlike [MultipleOf], it does not convert the number to a float64.
func IsMultipleOf[T Divisible[T]](path, in string, data, factor T) *errors.Validation {
	if !data.IsMultipleOf(factor) {
		return errors.NotMultipleOf(path, in, factor, data)
	}

	return nil
}

// displayedBound returns NaN if the text of the bound is not a number.
func displayedBound(bound interface{ String() string }) float64 {
	const bits = 64
	value, err := strconv.ParseFloat(bound.String(), bits)
	if err != nil {
		return math.NaN()
	}

	return value
}
