// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package validate

import (
	"testing"
	"uuid"

	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

func TestSchemaValidator_StdlibUUID(t *testing.T) {
	id := uuid.NewV7()

	for _, format := range []string{"uuid", "uuid7", ""} {
		schema := spec.StringProperty().Typed(stringType, format)
		require.NoErrorf(t, AgainstSchema(schema, id, strfmt.Default), "format %q", format)
		require.NoErrorf(t, AgainstSchema(schema, &id, strfmt.Default), "pointer, format %q", format)
	}

	err := AgainstSchema(spec.StringProperty().Typed(stringType, "uuid4"), id, strfmt.Default)
	require.Error(t, err)
	assert.StringContainsT(t, err.Error(), "must be of type uuid4")
}
