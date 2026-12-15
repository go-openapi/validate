// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

//go:build race

package testintegration

// raceEnabled is true when the tests run with -race.
//
// The race detector makes the tests several times slower. Use it to cut repetitions
// that check something other than data races.
const raceEnabled = true
