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

// isNilableType reports whether a value of type t can be compared
// with nil (pointer, slice, map, chan, func, and interface types).
// Type parameters are conservatively reported as not nilable: their
// constraint may admit non-nilable types, and comparing against nil
// must never produce an error in generated code.
func isNilableType(t Type) bool {
	if _, ok := t.(*TypeParam); ok {
		return false
	}
	switch t.Underlying().(type) {
	case *Pointer, *Slice, *Map, *Chan, *Signature, *Interface:
		return true
	}
	return false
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
	if cerr == nil || !isValid(cerr) {
		lower = false // an error was already reported
	}

	// The propagated value must implement error, and the enclosing
	// routine must be able to return it in its final result.
	if lower {
		if !AssignableTo(cerr, universeError) {
			check.errorf(s, InvalidPropagate, "cannot propagate: %s does not implement error", cerr)
			lower = false
		} else if last := sig.results.At(n - 1).Type(); !AssignableTo(cerr, last) {
			check.errorf(s, InvalidPropagate, "cannot propagate: cannot use %s as %s in return", cerr, last)
			lower = false
		}
	}

	if lower {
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
			if i < len(s.Lhs) && check.propagateKeep(s.Lhs[i], dst) {
				keep = s.Lhs[i]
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

		// if hidden != nil { return results } — for error types
		// that cannot be nil the condition is always true.
		var cond ast.Expr
		if isNilableType(cerr) {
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
