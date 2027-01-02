# GORE: Go With Return Error

GORE is a native language extension in this Go 1.28 toolchain fork for
automatic error propagation through a trailing blank assignment target.

When the compiler is run with `-gore`, an assignment whose final
left-hand side is `_` and whose right-hand side has a final result
implementing `error` propagates that error: if it is non-nil, the
enclosing function returns it immediately. If the error is nil,
execution continues normally with the remaining results assigned.

Ordinary Go source remains valid and unchanged. Without `-gore`, the
same source compiles as standard Go and simply discards the value
assigned to `_`. Non-error final results (comma-ok booleans, map index
lookups, type assertions, channel receives, and ordinary values) are
always treated as ordinary blank assignments, even with `-gore`.

## Enabling GORE

Enable GORE with the compiler flag `-gore`, normally through the go
command's `-gcflags`:

```sh
go run -gcflags=-gore .
go build -gcflags=-gore .
go test -gcflags=-gore .
```

In compiler tests use `// run -gcflags=-gore` or `// errorcheck -gore`.
Without `-gore`, the compiler behaves like standard Go and ignores the
blank-target propagation rule.

## Container image

The repository root contains a reusable `Dockerfile` that bootstraps and
packages GORE as a versioned toolchain image (`GORE_VERSION`):

```sh
docker build -t gore:go1.28rc1-gore.1 .
docker run --rm gore:go1.28rc1-gore.1 go version
```

The image keeps GORE at `/usr/local/gore` with `GOROOT` and `PATH` set, so
`go build -gcflags=-gore` uses the fork directly. BuildKit consumers can
also mount the source as a named context (`additional_contexts:
gore: ../gore`) and `COPY --from=gore / /gore`.

## Syntax

Under `-gore`, the final left-hand side element may be `_`:

```go
v, _ := f()          // propagate f's error; assign v on success
v, _ = f()           // same, assigning to an existing variable
_, _ = f()           // first _ discards the success value; final _ propagates
_ = onlyErr()        // error-only result; propagate it
_ := onlyErr()       // GORE-only: declare the hidden error and propagate
_ = f()              // GORE-only padding: discard earlier results, propagate error
_ := f()             // GORE-only padding with a short declaration
```

The rule applies to an assignment (`=` or `:=`) whose right-hand side is
exactly one expression, whose left-hand side is non-empty, and whose
final left-hand side is `_` (optionally parenthesized). All left-hand
side positions except the final `_` are ordinary targets and follow
normal Go assignment rules:

- The right-hand side is type-checked and evaluated once.
- The final result must have a typed result type that implements
  `error`. Only then does GORE activation trigger; the final `_` is
  replaced by a fresh hidden error variable and the propagation follows
  Rules A-C below.
- If the final result does not implement `error` (for example a `bool`
  from a comma-ok expression, an `int`, a map index, a type assertion, or
  a channel receive), the statement is an ordinary Go blank assignment
  with no propagation. This keeps ordinary source such as
  `s, _ := boolPair()`, `v, _ := m[k]`, `n, _ := x.(int)`, and
  `v, _ := <-ch` unchanged.
- Earlier `_` targets are ordinary blanks and contribute zero values
  under Rule B rather than preserved values under Rule A.
- `_ = f()` and `_ := f()` with a multi-result `f` pad earlier results
  with blanks only when propagation triggers; this GORE-only superset
  is not valid standard Go. The single-result error-only form
  `_ = f()` is valid standard Go and simply discards the error when
  `-gore` is off.
- The hidden error variable never counts as a new variable for `:=`.
  Thus `x, _ := f()` requires `x` to be new, and `_, _ := f()` reports
  `no new variables on left side of :=` when propagation triggers.
- The final `_` marker cannot appear in a simple-statement header context
  (`if`, `for`, `switch` initializers, `for` post statements, or
  `select` communication clauses). Propagation there reports
  `propagation statement not allowed here`.
- When propagation is valid, the enclosing function must have a final
  result that can hold the error; otherwise the same diagnostics are
  reported (`cannot propagate: enclosing routine has no results` or
  `cannot propagate: cannot use error as <T> in return`).

Compatibility example that is valid standard Go:

```go
func use(ok bool) (int, error) {
	v, _ := f(ok)   // standard Go: discards error; -gore: propagates it
	return v, nil
}
```

Compiling this file without `-gcflags=-gore` runs ordinary Go and never
returns early on the discarded error. Compiling with `-gcflags=-gore`
propagates the error; successful calls assign `v` identically.

## Semantics

Evaluation and propagation follow these rules:

1. The right-hand side is evaluated exactly once, before any assignment
   or error test, preserving normal Go evaluation order and side
   effects.
2. The final result must implement `error`. It is stored in a hidden,
   fresh error variable generated for that specific assignment.
   Hidden variables have names containing a prefix that cannot be spelled
   as a Go identifier (for example `.goreerr1`), so they can never
   collide with or shadow user identifiers. Every propagation in a
   function gets a distinct variable.
3. If the error is non-nil, the enclosing function returns immediately.
   The original error value is returned unchanged (unwrapped) in the
   final error result position.
4. If the error is nil, the success results are assigned to the
   ordinary left-hand side targets and execution continues with the next
   statement.
5. When the error type is not nilable (for example a concrete struct
   type implementing `error`), the error is always non-nil and the
   propagation always returns; no `!= nil` comparison is generated.

For nilable error types (pointer, slice, map, channel, function,
interface, unsafe pointer, or a type parameter whose type set consists
only of nilable types), the generated test is `hidden != nil`. Other
error types are treated as always non-nil.

A type-parameter error type whose constraint is merely `error` (or
otherwise admits both nilable and non-nilable types) cannot be compared
with `nil` in generated generic code, so it is conservatively treated
as always non-nil. Use a concrete error return type or a nilability-
restricted constraint such as `interface{ error; ~*MyError }` when a
generic function must distinguish a nil error value.

### `:=` versus `=`

- `x, _ := f()` declares the ordinary variables using normal Go short
  variable declaration rules. At least one ordinary variable must be
  new; blank `_` does not count as a new variable, so `_, _ := f()`
  reports `no new variables on left side of :=` even though the hidden
  error variable is fresh.
- `x, _ = f()` assigns to existing variables. The hidden error variable
  is still fresh and is never required to exist beforehand.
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

- **Rule A - preserve assignable success values.** If the position has
  a corresponding ordinary left-hand side target (a non-blank variable
  or other left-hand side expression) whose type is assignable to the
  function's result type, that target's value is returned unchanged.
  Assignability follows normal Go rules, including interface
  satisfaction. This preserves the success object when its type matches
  the enclosing function's return type.
- **Rule B - typed zero value.** If there is no corresponding target
  (for example `_ = f()` with an error-only callee but extra success
  results in the caller), the target is blank `_`, or the target type
  is not assignable to the result type, a hidden variable freshly
  declared with the result type is returned. It always holds the
  result type's zero value.
- **Rule C - error-only callees.** If the callee returns only `error`,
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
| Enclosing function has no results | `cannot propagate: enclosing routine has no results` |
| Enclosing final result cannot hold `error` | `cannot propagate: cannot use error as T in return` |
| `:=` with no new ordinary variable | `no new variables on left side of :=` |
| Target count differs from result count | normal assignment mismatch error |

No hidden variable name is ever included in an error message, and a
failed propagation does not leak hidden identifiers into later
diagnostics.

## Supported and Unsupported Cases

Supported:

- `v, _ := f()`, `s, i, _ := f()`, `v, _ = f()`, `_, _ = f()`,
  `_ = errorOnly()`, `_ := errorOnly()`, `_ = multiResult()`
- Assignment to existing variables, named and multiple results
- Preserving a success object when its type is assignable to the
  enclosing function's result type (Rule A), including interfaces
- Typed zero values for discarded, blank, missing, or incompatible
  success positions (Rule B), including error-only callees (Rule C)
- Functions returning pointers, structs, interfaces, strings, integers,
  and other values, provided the error slot is compatible
- Non-nilable concrete error types and nilability-restricted generic
  error constraints
- Methods, nested blocks, loops, closures, range-over-func loops, and
  multiple propagations in one function
- `gofmt`, `go/parser`, `go/ast`, `go/types`, `go vet`, and the
  compiler's own type checker

Unsupported / unchanged behavior:

- Propagation in non-statement positions (for example `if x, _ := f(); ...`)
- Final results that do not implement `error` (treated as ordinary Go
  blank assignments, not propagation)
- Comma-ok forms such as `v, _ := m[k]` or `v, _ := x.(T)`
- Enclosing functions with no results or with an incompatible final
  result position (reported only when propagation triggers)
- Assignment count mismatches between targets and results

## Standard Library Safety Guard

`cmd/go` passes `-std` when compiling standard library packages. The
compiler disables `-gore` lowering for those packages even when a broad
flag such as `-gcflags=all=-gore` is used, so the standard library is
always built with standard Go semantics. Standard library test packages,
including external tests that do not carry the `Standard` flag, are
guarded as well, and the go command forwards the effective setting to
vet and test analysis type-checking. GORE still applies to non-standard
packages compiled with the flag.

## Tooling

- `gofmt`, `go/parser`, and `go/ast` need no new node for `_`:
  blank-target propagation is syntactically an ordinary assignment, so
  formatting, parsing, and AST tooling work without special cases.
- `go/types` recognizes blank-target propagation only when
  `Config.Gore` is true. The compiler's `types2` config is driven by
  `-gore` (with the standard-library guard above).
- Tools that type-check source through `go/types` without `Config.Gore`
  treat compatible forms such as `v, _ := f()` as ordinary Go, which
  type-checks successfully. GORE-only superset forms such as
  `_ = multiResult()` or `_ := errorOnly()` require a tool configured
  with `Config.Gore`. The go command propagates the effective `-gore`
  setting (with the standard-library guard) to its analysis and vet
  configuration, so `go vet -gcflags=-gore` and
  `go test -gcflags=-gore` type-check with GORE enabled. Without that
  flag those tools use the default config and may reject GORE-only
  superset forms.
- `gopls` and other tools built against this fork's `go/ast`,
  `go/parser`, and `go/types` inherit support when they forward
  `Config.Gore` / the effective `-gore` setting. Tools that do not
  configure `Config.Gore` still accept compatible ordinary Go forms.

## Limitations

- Rule A on a non-name left-hand side (for example a selector or index
  expression whose operand has side effects) returns the target
  expression on the error path; keep such left-hand-side expressions
  side-effect free, or assign through a temporary variable first.
- Because `_` is also valid Go syntax, `-gore` can change the meaning of
  existing source that discards an error result in a function with a
  compatible error return position. Enable `-gore` deliberately for
  packages written or reviewed for GORE semantics.
- Generic error values whose constraint is merely `error` and does not
  guarantee nilability are treated as non-nil for propagation.
- GORE-only superset forms such as `_ = multiResult()` and
  `_ := errorOnly()` are not valid standard Go when `-gore` is off.

## Tests and Benchmarks

- `test/gore_blank.go` - end-to-end `// run -gcflags=-gore` test for
  blank-target propagation: `:=` and `=`, discarded and padded results,
  Rule A/B/C, selectors and indexes, leading blanks, closures, methods,
  generics, nilable generic error constraints, range-over-func loops,
  and single evaluation of the right-hand side.
- `test/gore_blank_normal.go` - proves the same compatible source remains
  ordinary Go without `-gore` (errors are discarded, evaluation order is
  unchanged, including in range-over-func loops and select receives).
- `test/gore_blank_err.go` - `// errorcheck -gore` diagnostics for
  invalid blank-target propagation and misplaced `_` markers.
- `src/go/types/gore_test.go` and
  `src/cmd/compile/internal/types2/gore_test.go` test `Config.Gore`
  on/off behavior, hidden variable counts, rejection cases, and
  benchmarks (`BenchmarkGoreBlankCheck`).
- `src/cmd/go/internal/work/gore_test.go` tests `-gore` flag detection
  and standard-library package guards.
