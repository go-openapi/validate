// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

// Package testintegration holds the slow tests that validate whole fixture corpora through the public API.
//
// The tests live in their own package so that go test builds them into a separate binary,
// which runs alongside the root package's binary instead of after it.
//
// The package contains no code outside its tests.
package testintegration
