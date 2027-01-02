// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"go/ast"
	"go/token"
	"internal/gore"
	. "internal/types/errors"
	"strconv"
)

// This file implements type checking of GORE (Go With Return Error)
// propagation statements:
//
//	x, ? := f()
//	x, ? = f()
//	? := f()
//
// where the configurable propagation token (gore.Token, "?" by
// default) marks the error result of the call. The statement is
// checked as the equivalent assignment (defining a fresh hidden error
// variable), error check, and implicit return, so that all recorded
// type information matches what the compiler would generate.

// hiddenVarName returns a fresh hidden variable name for the current
// function. The name contains the propagation token and therefore
// cannot be spelled as a Go identifier, so it can never collide with
// a user-defined identifier. Every hidden variable in a function gets
// a distinct name; names of nested function literals may repeat
// because their scopes are disjoint.
func (check *Checker) hiddenVarName(prefix string) string {
	check.goreSeq++
	return gore.TokenString + prefix + strconv.Itoa(check.goreSeq)
}

// propagateKeep reports whether the success value held in ordinary
// (the corresponding left-hand side expression of the propagation
// statement) can be returned as result i of the enclosing routine
// (GORE Rule A: preserve assignable success values).
func (check *Checker) propagateKeep(ordinary ast.Expr, dst Type) bool {
	if name, _ := ast.Unparen(ordinary).(*ast.Ident); name != nil {
		if name.Name == "_" {
			return false
		}
		obj, _ := check.lookup(name.Name).(*Var)
		if obj == nil || obj.typ == nil || !isValid(obj.typ) {
			return false
		}
		return AssignableTo(obj.typ, dst)
	}
	// Non-name left-hand side expressions (only possible with "=")
	// carry their type in the type information recorded by the
	// assignment.
	tv, ok := check.Types[ordinary]
	if !ok || tv.Type == nil || !isValid(tv.Type) {
		return false
	}
	return AssignableTo(tv.Type, dst)
}

// isBlankExpr reports whether e is the blank identifier, possibly
// parenthesized.
func isBlankExpr(e ast.Expr) bool {
	name, _ := ast.Unparen(e).(*ast.Ident)
	return name != nil && name.Name == "_"
}

// operandImplementsError reports whether the value of x has a typed
// result type that implements the predeclared error interface. Untyped
// values (including nil and untyped bool) are not treated as errors.
func (check *Checker) operandImplementsError(x *operand) bool {
	if x == nil || !x.isValid() {
		return false
	}
	t := x.typ()
	if t == nil || !isValid(t) || isUntyped(t) {
		return false
	}
	return AssignableTo(t, universeError)
}

// goreBlankAssign handles an assignment whose final left-hand side is
// the blank identifier when GORE is enabled. The right-hand side is
// type-checked once. If its final result implements error, the
// statement propagates that error like a GORE propagation statement;
// otherwise it is an ordinary Go assignment.
func (check *Checker) goreBlankAssign(s *ast.AssignStmt, lhs []ast.Expr, rhs ast.Expr, misplaced bool) {
	top := len(check.delayed)
	rhsList, commaOk := check.multiExpr(rhs, len(lhs) == 2)
	if len(rhsList) > 0 && check.operandImplementsError(rhsList[len(rhsList)-1]) {
		if misplaced {
			check.error(s, MisplacedPropagate, "propagation statement not allowed here")
		}
		check.propagateBlankAssign(s, lhs[:len(lhs)-1], rhs, rhsList, commaOk, top)
		return
	}

	// Not an error-producing result: ordinary Go assignment. Reuse the
	// already checked right-hand side so it is evaluated only once.
	origRhs := []ast.Expr{rhs}
	if s.Tok == token.DEFINE {
		check.shortVarDeclPrechecked(inNode(s, s.TokPos), lhs, origRhs, rhsList, commaOk, top)
	} else {
		check.assignVarsMulti(lhs, origRhs, rhsList, commaOk)
	}
}

// propagateBlankAssign validates an assignment whose final blank
// target was recognized as an error-producing GORE propagation target.
// The right-hand side operands in rhsList have already been checked
// once; delayed actions created by that check start at index top.
func (check *Checker) propagateBlankAssign(s *ast.AssignStmt, ordinary []ast.Expr, rhs ast.Expr, rhsList []*operand, commaOk bool, top int) {
	pos := s.Pos()

	// Record the original blank marker as a blank definition for tools.
	if len(s.Lhs) > 0 {
		if name, _ := ast.Unparen(s.Lhs[len(s.Lhs)-1]).(*ast.Ident); name != nil && name.Name == "_" {
			check.recordDef(name, nil)
		}
	}

	// The enclosing routine must have a final result that can hold
	// the propagated error.
	var sig *Signature
	n := 0
	if sig = check.sig; sig != nil && sig.results != nil {
		n = sig.results.Len()
	}
	lower := true
	if n == 0 {
		check.error(s, InvalidPropagate, "cannot propagate: enclosing routine has no results")
		lower = false
	}

	// For ":=" with ordinary variables at least one of them must be new;
	// the hidden error variable never counts.
	if s.Tok == token.DEFINE && len(ordinary) > 0 {
		hasNew := false
		skip := false
		seen := make(map[string]bool, len(ordinary))
		for _, e := range ordinary {
			name, _ := e.(*ast.Ident)
			if name == nil {
				skip = true // reported by the assignment below
				break
			}
			if name.Name == "_" {
				continue
			}
			if seen[name.Name] {
				skip = true // reported by the assignment below
				break
			}
			seen[name.Name] = true
			if check.scope.Lookup(name.Name) == nil {
				hasNew = true
			}
		}
		if !skip && !hasNew {
			check.softErrorf(s, NoNewVar, "no new variables on left side of :=")
		}
	}

	hidden := &ast.Ident{NamePos: pos, Name: check.hiddenVarName("err")}
	var cerr Type = Typ[Invalid]
	if len(rhsList) > 0 {
		if x := rhsList[len(rhsList)-1]; x.isValid() {
			if t := x.typ(); t != nil && isValid(t) {
				cerr = t
			}
		}
	}

	// If there are no ordinary targets ("_ = f()" or "_ := f()"), the
	// marker stands for the final result and earlier results are
	// discarded with blanks, like "? := f()".
	lhs := make([]ast.Expr, 0, len(ordinary)+1)
	if len(ordinary) == 0 && len(rhsList) > 1 {
		for k := 1; k < len(rhsList); k++ {
			lhs = append(lhs, &ast.Ident{NamePos: pos, Name: "_"})
		}
	}
	lhs = append(lhs, ordinary...)
	lhs = append(lhs, hidden)

	origRhs := []ast.Expr{rhs}
	switch {
	case s.Tok != token.DEFINE:
		// The hidden variable must exist before a regular assignment.
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Name, cerr), pos)
		check.assignVarsMulti(lhs, origRhs, rhsList, commaOk)
	case len(ordinary) > 0:
		// The short variable declaration declares the hidden variable
		// together with the ordinary targets.
		check.shortVarDeclPrechecked(inNode(s, s.TokPos), lhs, origRhs, rhsList, commaOk, top)
	default:
		// "_ := f()": declare the hidden variable directly, like "? := f()".
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Name, cerr), pos)
	}

	// The type of the propagated error is the type of the hidden
	// variable, as set above or assigned by the assignment.
	if obj, _ := check.lookup(hidden.Name).(*Var); obj != nil && obj.typ != nil {
		cerr = obj.typ
	}
	check.finishPropagate(s, ordinary, hidden, cerr, lower, n)
}

// finishPropagate validates the propagated error type against the
// enclosing routine and checks the generated error check and implicit
// return. It is shared by PropagateStmt and blank-target propagation.
func (check *Checker) finishPropagate(at positioner, ordinary []ast.Expr, hidden *ast.Ident, cerr Type, lower bool, n int) {
	if cerr == nil || !isValid(cerr) {
		lower = false // an error was already reported
	}

	// The propagated value must implement error, and the enclosing
	// routine must be able to return it in its final result.
	if lower {
		if !AssignableTo(cerr, universeError) {
			check.errorf(at, InvalidPropagate, "cannot propagate: %s does not implement error", cerr)
			lower = false
		} else if last := check.sig.results.At(n - 1).Type(); !AssignableTo(cerr, last) {
			check.errorf(at, InvalidPropagate, "cannot propagate: cannot use %s as %s in return", cerr, last)
			lower = false
		}
	}

	if lower {
		pos := at.Pos()
		sig := check.sig
		// Compute the results of the implicit return. The hidden
		// error always goes in the final position. Earlier
		// positions use the value assigned to the corresponding
		// left-hand side variable when that value is assignable to
		// the corresponding result of the enclosing routine (GORE
		// Rule A), and a fresh variable holding the zero value of
		// the result type otherwise (GORE Rules B and C).
		results := make([]ast.Expr, 0, n)
		for i := 0; i < n; i++ {
			if i == n-1 {
				results = append(results, hidden)
				continue
			}
			dst := sig.results.At(i).Type()
			var keep ast.Expr
			if i < len(ordinary) && check.propagateKeep(ordinary[i], dst) {
				keep = ordinary[i]
			} else {
				// A fresh hidden variable of the result type
				// holds the zero value; it is declared without
				// initializer and read (never assigned) by the
				// generated return.
				z := &ast.Ident{NamePos: pos, Name: check.hiddenVarName("zero")}
				check.declare(check.scope, z, newVar(LocalVar, pos, check.pkg, z.Name, dst), pos)
				keep = z
			}
			results = append(results, keep)
		}

		// if hidden != nil { return results } -- for error types
		// that cannot be nil the condition is always true.
		var cond ast.Expr
		if hasNil(cerr) {
			cond = &ast.BinaryExpr{
				X:     hidden,
				OpPos: pos,
				Op:    token.NEQ,
				Y:     &ast.Ident{NamePos: pos, Name: "nil"},
			}
		} else {
			cond = &ast.Ident{NamePos: pos, Name: "true"}
		}
		ret := &ast.ReturnStmt{
			Return:  pos,
			Results: results,
		}
		ifStmt := &ast.IfStmt{
			If:   pos,
			Cond: cond,
			Body: &ast.BlockStmt{Lbrace: pos, List: []ast.Stmt{ret}, Rbrace: pos},
		}
		check.stmt(0, ifStmt)
	} else {
		// Mark the hidden variable as used so that it does not
		// produce a spurious "declared and not used" error that
		// would leak its name.
		check.use(hidden)
	}
}

// propagateStmt typechecks the GORE propagation statement s. The
// statement is checked as the equivalent assignment (defining a fresh
// hidden error variable), error check, and implicit return; the
// generated statements are not retained because go/types only
// validates.
func (check *Checker) propagateStmt(s *ast.PropagateStmt) {
	pos := s.Pos()

	// Propagation operates on a single expression (a call) whose
	// final result is the error.
	if len(s.Rhs) != 1 {
		check.error(s, InvalidPropagate, "propagation requires a single expression")
		check.use(s.Rhs...)
		return
	}

	// The "=" form requires at least one ordinary variable on the
	// left-hand side; a bare "? = f()" is not part of the GORE syntax.
	if s.Tok != token.DEFINE && len(s.Lhs) == 0 {
		check.error(s, InvalidPropagate, "propagation with = requires at least one variable")
		check.multiExpr(s.Rhs[0], false)
		return
	}

	// The enclosing routine must have a final result that can hold
	// the propagated error.
	var sig *Signature
	n := 0
	if sig = check.sig; sig != nil && sig.results != nil {
		n = sig.results.Len()
	}
	lower := true
	if n == 0 {
		check.error(s, InvalidPropagate, "cannot propagate: enclosing routine has no results")
		lower = false
	}

	// For ":=" at least one ordinary variable on the left-hand side
	// must be new; the hidden error variable never counts. Repeated
	// names and non-name operands are reported by the assignment
	// below, so the pre-check is skipped for them.
	if s.Tok == token.DEFINE && len(s.Lhs) > 0 {
		hasNew := false
		skip := false
		seen := make(map[string]bool, len(s.Lhs))
		for _, e := range s.Lhs {
			name, _ := e.(*ast.Ident)
			if name == nil {
				skip = true // reported by the assignment below
				break
			}
			if name.Name == "_" {
				continue
			}
			if seen[name.Name] {
				skip = true // reported by the assignment below
				break
			}
			seen[name.Name] = true
			if check.scope.Lookup(name.Name) == nil {
				hasNew = true
			}
		}
		if !skip && !hasNew {
			check.softErrorf(s, NoNewVar, "no new variables on left side of :=")
		}
	}

	// Create the fresh hidden error variable.
	hidden := &ast.Ident{NamePos: pos, Name: check.hiddenVarName("err")}

	// The number of right-hand side values is not always known before
	// the right-hand side is checked: for "=" the hidden variable must
	// already exist (with its type) when the assignment is checked,
	// and for "? := f()" (no ordinary variables) it determines the
	// type of the hidden variable directly, because the assignment is
	// not checked again (its left-hand side matches the right-hand
	// side by construction; the compiler pads the discarded success
	// values with blanks in its lowering). In both cases the
	// right-hand side is checked here first; the assignment below
	// checks it again for "=" only.
	var rhsList []*operand
	rhsChecked := false
	if s.Tok != token.DEFINE || len(s.Lhs) == 0 {
		rhsList, _ = check.multiExpr(s.Rhs[0], s.Tok != token.DEFINE && len(s.Lhs) == 1)
		rhsChecked = true
	}

	// Derive the type of the propagated error from the checked
	// right-hand side (the final result).
	var cerr Type = Typ[Invalid]
	if len(rhsList) > 0 {
		if x := rhsList[len(rhsList)-1]; x.isValid() {
			if t := x.typ(); t != nil && isValid(t) {
				if isUntyped(t) {
					if t == Typ[UntypedNil] {
						check.error(s, InvalidPropagate, "cannot propagate: nil does not implement error")
					} else {
						cerr = Default(t)
					}
				} else {
					cerr = t
				}
			}
		}
	}

	// The hidden variable exists before the assignment for "=" and
	// for "? := f()" (both declared above with the type just derived);
	// for ":=" with ordinary variables the assignment declares it.
	checkAssign := true
	if rhsChecked {
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Name, cerr), pos)
		checkAssign = s.Tok != token.DEFINE
	}

	// Typecheck the assignment (the right-hand side is evaluated
	// exactly once at run time, here).
	if checkAssign {
		lhs := make([]ast.Expr, 0, len(s.Lhs)+1)
		lhs = append(lhs, s.Lhs...)
		lhs = append(lhs, hidden)
		assign := &ast.AssignStmt{
			Lhs:    lhs,
			TokPos: pos,
			Tok:    s.Tok,
			Rhs:    s.Rhs,
		}
		check.stmt(0, assign)
	}

	// The type of the propagated error is the type of the hidden
	// variable, as set above or assigned by the assignment.
	if obj, _ := check.lookup(hidden.Name).(*Var); obj != nil && obj.typ != nil {
		cerr = obj.typ
	}
	check.finishPropagate(s, s.Lhs, hidden, cerr, lower, n)
}
