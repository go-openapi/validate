# Spec validation rules

[`validate.Spec`][spec-func] and [`SpecValidator.Validate`][validator-validate] check a Swagger 2.0 document.
This page lists every check they run, the message it produces, and whether the message is an error or a warning.

The example messages come from running `swagger validate` on small specs, one per check.
Values in quotes (`"listPets"`, `"id"`) come from the spec being validated.

* [How validation runs](#how-validation-runs)
* [Paths](#paths)
* [Parameters](#parameters)
* [Operations and responses](#operations-and-responses)
* [Schemas and definitions](#schemas-and-definitions)
* [Default values](#default-values)
* [Examples](#examples)
* [References](#references)
* [Security](#security)
* [Unused components](#unused-components)
* [Names](#names)
* [Swagger 2.0 MUST and SHOULD rules](#swagger-20-must-and-should-rules)
* [What is not checked](#what-is-not-checked)
* [Known issues](#known-issues)

## How validation runs

`Validate` runs in stages:

1. **Meta-schema.** The document is validated against the Swagger 2.0 JSON schema embedded in
   [`go-openapi/spec`][spec-schema]. This stage enforces most of the specification's structure on its own:
   required fields, `swagger: "2.0"`, the `basePath` and `host` patterns, `schemes` values, URL and email formats,
   path keys starting with `/`, `x-` extension keys, and which keys each object accepts.
   Its messages read like `basePath in body should match '^/'` or `.foo in body is a forbidden property`.
2. **References.** Every `$ref` must resolve (see [References](#references)).
3. **Semantic checks.** Paths, parameters, operation ids, `items`, security requirements, discriminators,
   `collectionFormat`, `required` properties and `allOf` ancestry.
4. **Default values**, then **examples.**
5. **Warnings only:** unused components, dubious `$ref` locations, dubious names.

`SpecValidator.Options.ContinueOnErrors` decides whether a stage runs after an earlier one found errors.
It defaults to `false`: validation stops after stage 1, after stage 2, or after stage 3, as soon as errors exist.
[`SetContinueOnErrors`][set-continue] changes the default for every validator created afterwards.
`swagger validate` sets it to `true`, unless you pass `--stop-on-error`.

`Validate` returns two results. The first holds the errors in `Errors` and the warnings in `Warnings`.
The second holds the warnings only, as its `Errors`. A spec with warnings and no errors is valid.

`SpecValidator.Options.StrictPathParamUniqueness` defaults to `true`.
It turns on `PathOverlapError` and `PathStrippedParamGarbledWarning`.
Set it to `false` when path parameters may hold slashes, so that `/v1/{shelf}` and `/v1/{book}` do not collide.
It can only be set in Go code: `swagger validate` has no flag for it.

## Paths

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `NoValidPathErrorOrWarning` | error | the document has no `paths` (the meta-schema rejects this too) | `spec has no valid path defined` |
| `NoValidPathErrorOrWarning` | warning | `paths` is empty: `paths: {}` | `spec has no valid path defined` |
| `EmptyPathParameterError` | error | a path contains `{}` | `"/pets/{}" contains an empty path parameter` |
| `PathParamNotInPathError` | error | a parameter `in: path` has no matching `{name}` in the path | `path param "id" is not present in path "/pets"` |
| `NoParameterInPathError` | error | a `{name}` in the path has no matching `in: path` parameter | `path param "{id}" has no parameter definition` |
| `PathParamNotUniqueError` | error | the same `{name}` appears twice in one path | `params in path "/pets/{id}/owners/{id}" must be unique: "{id}" conflicts with "{id}"` |
| `PathOverlapError` | error | two paths with the same method are equal once every `{name}` is replaced by the same placeholder (strict mode) | `path /pets/{id} overlaps with /pets/{name}` |
| `PathParamGarbledWarning` | warning | a `{name}` contains white space | `in path "/pets/{pet id}", param "{pet id}" contains {,} or white space. Albeit not stricly illegal, this is probably no what you want` |
| `PathStrippedParamGarbledWarning` | warning | the path still holds `{`, `}` or white space once every `{name}` is removed (strict mode) | `path stripped from path parameters /pets/a b contains {,} or white space. This is probably no what you want.` |

## Parameters

Checked on every operation, after `$ref` resolution. Parameters declared on the path item count for each of its
operations, except for `DuplicateParamNameError`, which only looks at the operation's own list.

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `PathParamRequiredError` | error | a parameter `in: path` lacks `required: true` (the meta-schema rejects this too) | `in operation "getPet",path param "id" must be declared as required` |
| `DuplicateParamNameError` | error | two parameters of an operation share `in` and `name` | `duplicate parameter name "limit" for "query" in operation "listPets"` |
| `MultipleBodyParamError` | error | an operation has more than one `in: body` parameter | `operation "addPet" has more than 1 body param: ["a" "b"]` |
| `BothFormDataAndBodyError` | error | an operation has both `in: body` and `in: formData` parameters | `operation "addPet" has both formData and body parameters. Only one such In: type may be used for a given operation` |
| `InvalidParameterDefinitionError` | error | a body parameter has a non-object `type` or no `schema`, or another parameter has no `type` (the meta-schema rejects these too) | `invalid definition for parameter b in body in operation "addPet"` |
| `InvalidParameterDefinitionAsSchemaError` | error | a parameter that is not `in: body` has a `schema` (the meta-schema rejects this too) | `invalid definition as Schema for parameter q in query in operation "listPets"` |
| `RefShouldNotHaveSiblingsWarning` | warning | a parameter `$ref` has sibling keys, and resolving the whole document failed on another `$ref` | `$ref property should have no sibling in "addPet".b` |
| `SomeParametersBrokenError` | error | a parameter `$ref` on the path item does not resolve, or resolves to something other than a parameter | `some parameters definitions are broken in "/pets".GET. Cannot carry on full checks on parameters for operation listPets` |
| `ArrayInParamRequiresItemsError` | error | a parameter, or its `items`, has `type: array` and no `items` (the meta-schema rejects this too) | `param "q" for "listPets" is a collection without an element type (array requires item definition)` |
| `InvalidPatternInParamError` | error | a parameter's `pattern` is not a valid Go regular expression | `operation "listPets" has invalid pattern in param "q": "a(b"` |
| `ParamValidationTypeMismatch` | warning | a parameter carries numeric keywords without a numeric type, `minLength`/`maxLength`/`pattern` without `type: string`, or array keywords without `type: array` | `validation keywords of parameter "q" in path "/pets" don't match its type string` |
| `CollectionFormatIgnoredWarning` | warning | a parameter, a header or their `items` has `collectionFormat` and a type other than `array` | `collectionFormat "csv" is ignored in parameter "q": it joins the members of an array, and the type is "string"` |

## Operations and responses

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `NonUniqueOperationIDError` | error | two operations have the same `operationId`; an operation without one is named `METHOD path` | `"dup" is defined 2 times` |
| `NoValidResponseError` | error | an operation has no `responses` (the meta-schema always rejects this first) | `operation "listPets" has no valid response` |
| `ArrayInHeaderRequiresItemsError` | error | a response header has `type: array` and no `items` (the meta-schema rejects this too) | `header "X-Rate" for "listPets" is a collection without an element type (array requires items definition)` |
| `InvalidPatternInHeaderError` | error | a response header's `pattern` is not a valid Go regular expression | `in operation "listPets", header X-Rate for response 200 has invalid pattern "a(b": error parsing regexp: missing closing ): ` + "`a(b`" |
| `RefNotAllowedInHeaderError` | error | a response header uses `$ref`; reported by the meta-schema stage, next to its own messages | `in "paths./pets.get.responses.200": $ref are not allowed in headers. In context for header "X-Rate", one may not use $ref=":#/definitions/Rate"` |

## Schemas and definitions

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `ArrayRequiresItemsError` | error | an inline body parameter or response schema has `type: array` and no `items` (the meta-schema rejects this too, everywhere) | `body param "body" for "addPet" is a collection without an element type (array requires items definition)` |
| `InvalidItemsPatternError` | error | the `items` of such an inline array schema has a `pattern` that is not a valid Go regular expression | `response body for "listPets" has invalid items pattern: "(["` |
| `InvalidPatternInError` | error | any schema, or the `items` of a parameter, has a `pattern` that is not a valid Go regular expression | `definitions.Pet.name in body has invalid pattern: "(["` |
| `InvalidPatternError` | error | a `patternProperties` key is not a valid Go regular expression, in a schema that also has `required` | `pattern "([" is invalid in Pet` |
| `RequiredButNotDefinedError` | error | a definition lists in `required` a property that neither its `properties`, its `allOf` members, its `patternProperties` nor its `additionalProperties` declare | `"name" is present in required but not defined as property in definition "Pet"` |
| `RequiredButNotDefinedInSchemaError` | error | the same, in a schema nested in a definition | `"name" is present in required but not defined as property in schema "Pet.owner"` |
| `ReadOnlyAndRequiredWarning` | warning | a property listed in `required` is `readOnly: true` | `Required property id in "Pet" should not be marked as both required and readOnly` |
| `DiscriminatorNotDefinedError` | error | a definition's `discriminator` names a property the definition does not declare, `allOf` members included | `discriminator "kind" of "Pet" is not defined as a property of that schema` |
| `DiscriminatorNotRequiredError` | error | the `discriminator` property is not in `required` | `discriminator "kind" of "Pet" is not in the required property list` |
| `DuplicatePropertiesError` | error | two `allOf` members of a definition declare the same property | `definition "Dog" contains duplicate properties: [Dog.name]` |
| `CircularAncestryDefinitionError` | error | a definition's `allOf` leads back to the definition itself | `definition "A" has circular ancestry: [#/definitions/A]` |

## Default values

A `default` must validate against the schema or the simple type it sits in: type, format, enum and limits.
Defaults are checked in operation parameters and their `items` at any depth, in body parameter schemas, response
headers and their `items`, response schemas, and every definition. Definitions are walked through `properties`,
`patternProperties`, `additionalProperties`, `items`, `additionalItems` and `allOf`.

Each message below comes with a second message that names the failing constraint, such as
`limit in query should be less than or equal to 5`.

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `DefaultValueDoesNotValidateError` | error | a parameter's `default`, or a `default` in a body parameter's schema, fails | `default value for limit in query does not validate its schema` |
| `DefaultValueItemsDoesNotValidateError` | error | a `default` in a parameter's `items` fails | `default value for ids.items in query does not validate its schema` |
| `DefaultValueHeaderDoesNotValidateError` | error | a response header's `default` fails | `in operation "listPets", default value in header X-Rate for response 200 does not validate its schema` |
| `DefaultValueHeaderItemsDoesNotValidateError` | error | a `default` in a response header's `items` fails | `in operation "listPets", default value in header.items X-Rate for response 200 does not validate its schema` |
| `DefaultValueInDoesNotValidateError` | error | a `default` in a response schema fails | `in operation "listPets", default value in response 200 does not validate its schema` |
| `RequiredHasDefaultWarning` | warning | a parameter that is not `in: body` has both `required: true` and a `default` | `limit in query has a default value and is required as parameter` |

A `default` inside a definition fails with the constraint message only. The path lists property names without
`properties`, as in `definitions.Pet.owner.age.default in body should be less than or equal to 5`.

## Examples

Examples are checked in the same places as defaults. **A bad example is a warning, not an error**, even though the
constant names end in `Error`. The meta-schema forbids `example` on parameters that are not `in: body`, on headers
and on `items`, so the warnings for those places come after a meta-schema error.

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `ExampleValueDoesNotValidateError` | warning | an `example` in a body parameter's schema fails | `example value for body in body does not validate its schema` |
| `ExampleValueItemsDoesNotValidateError` | warning | an `example` in a parameter's `items` fails | `example value for ids.items in query does not validate its schema` |
| `ExampleValueHeaderDoesNotValidateError` | warning | a response header's `example` fails | `in operation "listPets", example value in header X-Rate for response 200 does not validate its schema` |
| `ExampleValueHeaderItemsDoesNotValidateError` | warning | an `example` in a response header's `items` fails | `in operation "listPets", example value in header.items X-Rate for response 200 does not validate its schema` |
| `ExampleValueInDoesNotValidateError` | warning | an `example` in a response schema fails | `in operation "listPets", example value in response 200 does not validate its schema` |
| `ExamplesWithoutSchemaWarning` | warning | a response has `examples` and no `schema` | `Examples provided without schema in operation "listPets", response 200` |
| `ExamplesMimeNotSupportedWarning` | warning | a response has a `schema` and `examples`, and no `examples` key is exactly `application/json` | `No validation attempt for examples for media types other than application/json, in operation "listPets", response 200` |

Only the `application/json` entry of a response's `examples` is checked against the response schema.
A bad value there gives the constraint message only, as a warning:
`paths./pets.get.responses.200.examples in body should be less than or equal to 5`.

## References

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `InvalidReferenceError` | error | a `$ref` points to a local file that does not exist, or uses a scheme other than `http`, `https` or `file` | `invalid ref "./nope.yaml#/Pet"` |
| `UnresolvedReferencesError` | error | resolving the whole document fails on any `$ref`; skipped after an `InvalidReferenceError` | `some references could not be resolved in spec. First found: nil value has no field "Missing": JSON pointer error` |
| `CannotResolveReferenceError` | error | a `$ref` in a parameter, a response, or a definition's `allOf` does not resolve when a later check follows it | `could not resolve reference in "/pets".GET to $ref #/parameters/Missing: object has no key "parameters": JSON pointer error` |
| `DubiousAbsoluteRefWarning` | warning | a `$ref` is an absolute local path (`/x`, `file://`, `C:\`) outside the directory of the spec; today it always comes with an `InvalidReferenceError`, see [Known issues](#known-issues) | `$ref "/etc/x.yaml#/Pet" points to an absolute or local file location that escapes the spec's base path: this may be unsafe with adversarial specs` |
| `DubiousMultipleHostsWarning` | warning | remote `$ref`s point to two or more hosts | `$ref values point to 2 distinct remote hosts (a.example.com, b.example.com): a spec referencing multiple hosts may be unsafe` |

One broken `$ref` usually gives two or three of these messages:

| Broken `$ref` | Messages |
|---|---|
| in a parameter or a response | `UnresolvedReferencesError` and `CannotResolveReferenceError` |
| in a schema under a response | `UnresolvedReferencesError` and `CannotResolveReferenceError` with an empty `$ref` |
| in a definition's `allOf` | `UnresolvedReferencesError` and two `CannotResolveReferenceError` |
| in a path item | `UnresolvedReferencesError` |
| to a missing local file | `InvalidReferenceError` and `CannotResolveReferenceError` with an empty `$ref` |

A `$ref` only has to resolve: what it points to is not checked. `schema: {$ref: '#/info'}` passes.

## Security

Security requirements are checked at the top level and on each operation.

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `SecuritySchemeNotDeclaredError` | error | a requirement names a scheme that `securityDefinitions` does not declare | `security requirement "nope" is not declared in securityDefinitions` |
| `SecurityScopesNotEmptyError` | error | a requirement lists scopes for a scheme that is not `oauth2` | `security requirement "key" lists scopes (read), but the security scheme it names is of type "apiKey": only oauth2 requirements carry scopes` |
| `SecurityScopeNotDeclaredWarning` | warning | an `oauth2` requirement asks for a scope its scheme does not list in `scopes` | `security requirement "oauth" requires scope "write", which the security scheme does not declare` |

The meta-schema rejects a scope listed twice in one requirement: `security.0.oauth in body shouldn't contain duplicates`.

## Unused components

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `UnusedDefinitionWarning` | warning | no `$ref` points to a definition | `definition "#/definitions/Pet" is not used anywhere` |
| `UnusedParamWarning` | warning | no `$ref` points to a parameter under the top-level `parameters` | `parameter "#/parameters/limit" is not used anywhere` |
| `UnusedResponseWarning` | warning | no `$ref` points to a response under the top-level `responses` | `response "#/responses/NotFound" is not used anywhere` |

A definition referenced only by another unused definition does not get a warning.
Defaults and examples in unused top-level parameters and responses are not checked.

## Names

| Message constant | Level | Fires when | Example message |
|---|---|---|---|
| `DubiousNameWarning` | warning | a name contains a line break (`\n` or `\r`) | `operationId "list\nPets" contains a line break: code generated from this spec may be unsafe` |

The check covers tag names, security definition keys, `apiKey` names, top-level parameter and response keys,
parameter names, header names, paths, operation ids, definition keys, discriminators and property names.
Code generators print these names into comments and string literals, where a line break ends a `//` comment.

## Swagger 2.0 MUST and SHOULD rules

The [Swagger 2.0 specification][swagger-spec] states these rules with MUST or SHOULD. The last column names the check
that enforces each one.

| Rule | Checked by |
|---|---|
| `swagger` MUST be `"2.0"` | meta-schema; any other value panics, see [Known issues](#known-issues) |
| `host` MUST be the host only, with no scheme nor sub-path | meta-schema |
| `basePath` MUST start with `/` | meta-schema |
| `schemes` values MUST be `http`, `https`, `ws` or `wss` | meta-schema |
| a path MUST begin with `/` | meta-schema |
| an extension key MUST begin with `x-` | meta-schema |
| a contact `url`, license `url` and external docs `url` MUST be URLs; a contact `email` MUST be an email | meta-schema |
| `consumes` and `produces` values MUST be MIME types | not checked |
| each tag name MUST be unique | not checked; the meta-schema only rejects two identical tag objects |
| a path parameter's `name` MUST match a segment of the path | `PathParamNotInPathError` |
| a path parameter MUST have `required: true` | meta-schema, `PathParamRequiredError` |
| the parameter list MUST NOT include duplicates (same `name` and `in`) | `DuplicateParamNameError`, for the operation's own parameters only |
| there can be one body parameter at most | `MultipleBodyParamError` |
| body and form parameters cannot exist together | `BothFormDataAndBodyError` |
| a parameter's `type` MUST be a simple type; `file` only `in: formData` | meta-schema |
| with `type: file`, `consumes` MUST be `multipart/form-data` or `application/x-www-form-urlencoded` | not checked |
| `operationId` MUST be unique | `NonUniqueOperationIDError` |
| the Responses Object MUST contain at least one response code | meta-schema |
| ... and it SHOULD be a successful response | not checked |
| a `default` MUST conform to its type | `DefaultValue*` errors |
| an example SHOULD match the response it illustrates | `ExampleValue*` warnings |
| an `examples` key MUST be one of the operation's `produces` | not checked |
| a discriminator property MUST be defined in the schema and MUST be required | `DiscriminatorNotDefinedError`, `DiscriminatorNotRequiredError` |
| a `readOnly` property SHOULD NOT be required | `ReadOnlyAndRequiredWarning` |
| a security requirement name MUST match a declared security scheme | `SecuritySchemeNotDeclaredError` |
| only an `oauth2` requirement lists scopes; for other types the list MUST be empty | `SecurityScopesNotEmptyError` |
| a path item `$ref` MUST point to a Path Item Object | not checked: any target that resolves passes |
| `summary` SHOULD be under 120 characters | not checked |

## What is not checked

Beyond the rules marked "not checked" above:

* Scopes declared twice in an `oauth2` scheme. `scopes` is a map, so the last value wins.
* The kind of object a `$ref` points to.
* `required` and `discriminator` in inline body parameter and response schemas: only definitions are checked.
* Duplicate parameters on the path item.
* `properties` written next to `allOf` in the same definition, for `DuplicatePropertiesError`.
* Defaults and examples in unused top-level parameters and responses.
* Response `examples` under any key other than `application/json`, including `application/json; charset=utf-8`.
* Patterns are compiled with Go `regexp`. A valid ECMA pattern that Go does not support, such as a lookbehind,
  fails as an invalid pattern.
* Numbers beyond `math.MaxFloat64`.

## Known issues

These are defects in the current release, listed so that a reader can tell a defect from intended behaviour.

* `swagger: "3.0"` makes `Validate` panic with a nil pointer dereference in `loads.Document.Pristine`,
  which ignores the error that `loads.Analyzed` returns for a version other than `2.0`.
* Any absolute local `$ref` gives `InvalidReferenceError`, even when the file exists beneath the spec's directory:
  `spec.Ref.IsValidURI` joins the spec's directory with a path that is already absolute.
* `DubiousAbsoluteRefWarning` compares paths as strings, so its result depends on whether the spec path was given
  as relative or absolute.
* A malformed `$ref` in a schema, such as `%zz`, is dropped without an error by `go-openapi/spec`.
* Every meta-schema error on a parameter is reported twice: once at `parameters.0` and once at `parameters.<name>`.
  The `oneOf` alternatives add messages such as `parameters.0.in in body should be one of [header]`.
* `PathOverlapError` reports a false overlap between a literal segment `X` and a `{name}`, as in `/pets/X` and
  `/pets/{id}`.
* `NonUniqueOperationIDError` reports a false duplicate when an `operationId` equals `METHOD path` of an operation
  that has no `operationId`.
* `PathParamGarbledWarning` fires on white space only, although its message mentions `{` and `}`.
* `RefShouldNotHaveSiblingsWarning` fires only when another `$ref` in the document fails to resolve.
* An invalid `pattern` in a response schema adds a `DefaultValueInDoesNotValidateError` and an
  `ExampleValueInDoesNotValidateError`, although the spec has no default and no example.
* One invalid `pattern` in a definition reached from a response is reported twice, at both locations.
  `InvalidPatternInError` labels definitions `in body`.
* `UnusedDefinitionWarning` fires for a definition used only from a parameter `$ref`, and for keys that need
  percent-encoding in a `$ref`.
* `CircularAncestryDefinitionError` names the definition, not the loop.
* Message text: `"getPet",path` lacks a space, "stricly" and "probably no what you want" are misspelt,
  `RefNotAllowedInHeaderError` prints a stray `":`.
* `InvalidResponseDefinitionAsSchemaError` and `InvalidObject` are defined but cannot be produced by
  `swagger validate`.

[spec-func]: https://pkg.go.dev/github.com/go-openapi/validate#Spec
[validator-validate]: https://pkg.go.dev/github.com/go-openapi/validate#SpecValidator.Validate
[set-continue]: https://pkg.go.dev/github.com/go-openapi/validate#SetContinueOnErrors
[spec-schema]: https://github.com/go-openapi/spec/blob/master/schemas/v2/schema.json
[swagger-spec]: https://github.com/OAI/OpenAPI-Specification/blob/main/versions/2.0.md
