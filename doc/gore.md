# GORE: Go With Return Error

GORE is a native language extension in this Go 1.28 toolchain fork for
automatic error propagation. A propagation statement marks the final
error result of an expression with a configurable propagation token
(`?` by default) and, if that error is non-nil, returns it from the
enclosing function. If the error is nil, execution continues normally
with the remaining results assigned.

## Syntax

```go
x, ? := f()          // short variable declaration (define)
x, y, ? := f()       // multiple ordinary results
x, ? = f()           // assignment to existing variables
? := f()             // error-only result; no ordinary left-hand side
```

The propagation marker is the final element of the left-hand side and
must be followed by exactly one expression on the right-hand side:

```go
Marker := gore.TokenString // "?" by default
PropagateStmt = Lhs [ "," ] Marker ( ":=" | "=" ) Rhs .
```

Notes:

- The marker is not an ordinary variable and cannot be used as one.
- `Lhs` may be empty only with `:=`. A bare `? = f()` is rejected
  (`propagation with = requires at least one variable`).
- A propagation statement is only allowed as a statement. It is
  rejected in contexts such as an `if` initializer or a `for` post
  statement (`propagation statement not allowed here`).
- The right-hand side must be a single expression (normally a call)
  whose final result is the error. Multiple right-hand side
  expressions are rejected (`propagation requires a single expression`).

## Semantics

Evaluation and propagation follow these rules:

1. The right-hand side is evaluated exactly once, before any assignment
   or error test, preserving normal Go evaluation order and side
   effects.
2. The final result must implement `error`. It is stored in a hidden,
   fresh error variable generated for that specific propagation
   statement. Hidden variables have names containing the propagation
   token (for example `?err1`), which cannot be spelled as Go
   identifiers, so they can never collide with or shadow user
   identifiers. Every propagation in a function gets a distinct
   variable.
3. If the error is non-nil, the enclosing function returns
   immediately. The original error value is returned unchanged
   (unwrapped) in the final error result position.
4. If the error is nil, the success results are assigned to the
   ordinary left-hand side targets and execution continues with the
   next statement.
5. When the error type is not nilable (for example a concrete struct
   type implementing `error`), the error is always non-nil and the
   propagation always returns; no `!= nil` comparison is generated.

For nilable error types (pointer, slice, map, channel, function, or
interface), the generated test is `hidden != nil`. Other error types
are treated as always non-nil.

### `:=` versus `=`

- `x, ? := f()` declares the ordinary variables using normal Go short
  variable declaration rules. At least one ordinary variable must be
  new; blank `_` does not count as a new variable, so `_, ? := f()`
  reports `no new variables on left side of :=` even though the hidden
  error variable is fresh.
- `x, ? = f()` assigns to existing variables. The hidden error
  variable is still fresh and is never required to exist beforehand.
  Blank targets such as `_, ? = f()` are valid.
- In both forms, the number and types of the ordinary targets must
  match the ordinary results of the expression. A special case allows
  an error-only expression (one result, `error`) in a function with
  additional success results.

## Automatic Return Values

The enclosing function must have a final result position whose type can
hold the propagated error (`error` is assignable to it). Otherwise the
statement is rejected with
`cannot propagate: cannot use error as <T> in return`; a function with
no results reports `cannot propagate: enclosing routine has no results`.

For each earlier result position of the enclosing function, the
compiler generates the returned value as follows:

- **Rule A — preserve assignable success values.** If the position has
  a corresponding ordinary left-hand side target (a non-blank variable
  or other left-hand side expression) whose type is assignable to the
  function's result type, that target's value is returned unchanged.
  Assignability follows normal Go rules, including interface
  satisfaction.
- **Rule B — typed zero value.** If there is no corresponding target
  (for example `? := f()` with an error-only callee but extra success
  results in the caller), the target is blank `_`, or the target type
  is not assignable to the result type, a hidden variable freshly
  declared with the result type is returned. It always holds the
  result type's zero value.
- **Rule C — error-only callees.** If the callee returns only `error`,
  every earlier result position uses Rule B (a typed zero value). If
  the callee returns more ordinary results than the caller has
  non-error positions assigned, the excess ordinary results must be
  matched by targets (including blank `_`) or normal assignment
  mismatch errors are reported.

Named results and functions with multiple results are supported. When
the function has named results, targets that refer to those result
variables follow the same rules.

## Type Compatibility and Diagnostics

Propagation diagnostics include:

| Condition | Diagnostic |
| --- | --- |
| Propagation not in statement context | `propagation statement not allowed here` |
| `? = f()` with no ordinary target | `propagation with = requires at least one variable` |
| Multiple right-hand side expressions | `propagation requires a single expression` |
| Enclosing function has no results | `cannot propagate: enclosing routine has no results` |
| Enclosing final result cannot hold `error` | `cannot propagate: cannot use error as T in return` |
| Callee final result does not implement `error` | `cannot propagate: T does not implement error` |
| Untyped `nil` result | `cannot propagate: nil does not implement error` |
| Comma-ok expression (final result is `bool`) | `cannot propagate: bool does not implement error` |
| `:=` with no new ordinary variable | `no new variables on left side of :=` |
| Target count differs from result count | normal assignment mismatch error |

No hidden variable name is ever included in an error message, and a
failed propagation does not leak hidden identifiers into later
diagnostics.

## Supported and Unsupported Cases

Supported:

- `x, ? := f()`, `x, y, ? := f()`, `x, ? = f()`, `? := f()`
- Assignments to existing variables, blank targets (`_, ? = f()`),
  named and multiple results
- Functions returning pointers, structs, interfaces, strings,
  integers, and other values, provided the error slot is compatible
- Error-only callees, including in a function returning only `error`
- Non-nilable concrete error types
- Methods, nested blocks, loops, closures, and multiple propagations
  in one function
- `gofmt`, `go/parser`, `go/ast`, `go/types`, `go vet`, and the
  compiler's own type checker

Unsupported (reported as errors):

- `? = f()` (no ordinary target)
- `_, ? := f()` when `_` is the only ordinary target
- Propagation in non-statement positions (for example `if x, ? := f(); ...`)
- Multiple right-hand side expressions (`x, ? := f(), g()`)
- Comma-ok forms such as `v, ? := m[k]` or `v, ? := x.(T)`
- Untyped `nil` as the propagated expression
- Callees whose final result does not implement `error`
- Enclosing functions with no results or with an incompatible final
  result position
- Assignment count mismatches between targets and results

## Examples

Standard Go:

```go
func CreateUser(name string) (*User, error) {
	db, err := database.Connect()
	if err != nil {
		return nil, err
	}
	config, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	user, err := db.CreateUser(name, config)
	if err != nil {
		return nil, err
	}
	return user, nil
}
```

With GORE:

```go
func CreateUser(name string) (*User, error) {
	db, ? := database.Connect()
	config, ? := LoadConfig()
	user, ? := db.CreateUser(name, config)
	return user, nil
}
```

When `LoadConfig` fails with `err`, the second statement returns the
zero `*User` (Rule B) and the original `err` from `CreateUser`.

## Configurable Propagation Token

The propagation token is defined in exactly one place:

```go
// src/internal/gore/gore.go
const Token = '?'
```

No runtime configuration is used and no generated files or other source
files need to be edited. To change the token:

1. Edit `const Token` in `src/internal/gore/gore.go`.
2. Choose a token accepted by `gore.Valid`: `?`, `$`, `@`, `#`, or `^`.
   The first four are dedicated tokens that are not otherwise part of
   Go's lexical grammar. `^` is contextual: it remains the ordinary XOR
   operator everywhere else and is recognized as the propagation marker
   only in the final left-hand-side marker position of a propagation
   statement.
3. Rebuild the toolchain (for example with `make.bat` on Windows or
   `./make.bash` on Unix). This rebuilds the compiler, standard tools,
   and installed packages that depend on the token (for example
   `go/printer`, `go/token`, and `go/parser`).
4. Run `go test internal/gore` to verify the central token is valid and
   that its textual spelling matches `gore.TokenString`.

Changing `Token` affects parser recognition, token spelling, printer
output, diagnostics, and generated hidden variable names consistently.
Code written for a different token must be updated or converted along
with the toolchain rebuild. Existing ordinary Go programs remain
unchanged, including programs using `^` as XOR when `^` is selected.

## Tooling and Limitations

- **gofmt / go/printer**: prints propagation statements with the
  configured token and preserves their layout.
- **go/parser and go/ast**: represent propagation statements with
  `*ast.PropagateStmt` (`Lhs`, `MarkerPos`, `TokPos`, `Tok`, `Rhs`) or
  `*syntax.PropagateStmt` in the compiler's syntax tree.
- **go/types and cmd/compile/internal/types2**: validate GORE rules and
  record hidden variables consistently; `go/types` validates without
  generating code, while the compiler lowers statements into assignment,
  error check, and return statements for code generation.
- **go vet**: the vendored `golang.org/x/tools` analyzers (inspector,
  astutil, CFG builder, satisfy, unreachable, and related passes) were
  updated to walk `PropagateStmt` nodes, so `go vet` runs cleanly on
  GORE code.
- **gopls and other external tools**: tools built on this fork's
  `go/ast`, `go/types`, and parser inherit GORE support. External tools
  bundled with their own older copies of the Go AST/type checker (or
  older `x/tools` switches that do not know `PropagateStmt`) must be
  rebuilt against this toolchain to recognize GORE syntax; until then
  they may report parse errors or fail to analyze GORE statements.
  `gopls` itself is not built in this repository and was not rebuilt as
  part of this change.
- **Spec addendum**: GORE adds the `PropagateStmt` production described
  above and the following semantic rules to the Go language: the
  propagation marker is a statement-level construct only; it evaluates
  its right-hand side once; it binds a fresh internal error variable per
  statement; on a non-nil error it returns the original error from the
  final error result position of the enclosing function; and it fills
  preceding result positions using Rules A–C above. All other Go
  syntax and semantics are unchanged.

## Tests and Benchmarks

- `test/gore.go` — end-to-end `// run` test covering both assignment
  forms, all return rules, error-only callees, named results,
  non-nilable error types, methods, closures, interfaces, structs,
  loops, shadowing, evaluation order, and original error preservation.
- `test/gore_err.go` — `// errorcheck` rejection cases and diagnostics.
- `src/internal/types/testdata/check/gore.go` — shared `go/types` and
  `types2` type-checking positive and negative cases.
- `src/go/parser/gore_test.go`, `src/go/printer/gore_test.go` — parsing,
  token spelling, position, and formatting tests.
- `src/go/types/gore_test.go`, `src/cmd/compile/internal/types2/gore_test.go` —
  hidden variable verification and type-checking benchmarks
  (`BenchmarkGoreCheck`).
- `src/internal/gore/gore_test.go` — central token validation and
  `BenchmarkToken`.
