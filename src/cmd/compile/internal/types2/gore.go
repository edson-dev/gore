// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	"internal/gore"
	. "internal/types/errors"
	"strconv"
)

// This file implements type checking and lowering of GORE (Go With
// Return Error) propagation statements:
//
//	x, ? := f()
//	x, ? = f()
//	? := f()
//
// where the configurable propagation token (gore.Token, "?" by
// default) marks the error result of the call. The type checker
// validates the statement and lowers it into a assignment (defining a
// fresh hidden error variable), an error check, and an implicit
// return, which are stored in PropagateStmt.Lowered for the compiler
// writer to emit.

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

// listOrSingleExpr returns exprs as an expression: the single element
// itself if there is exactly one, and a list expression otherwise.
// exprs must not be empty.
func listOrSingleExpr(pos syntax.Pos, exprs []syntax.Expr) syntax.Expr {
	if len(exprs) == 1 {
		return exprs[0]
	}
	l := new(syntax.ListExpr)
	l.SetPos(pos)
	l.ElemList = exprs
	return l
}

// varDeclStmt builds a synthetic "var name1, name2, ..." declaration
// without an initializer. It is only used for the compiler writer (to
// introduce locals that are read but never assigned, such as the
// zero-value variables of the implicit return); it is never
// type-checked.
func varDeclStmt(pos syntax.Pos, names []*syntax.Name) syntax.Stmt {
	vd := new(syntax.VarDecl)
	vd.SetPos(pos)
	vd.NameList = names
	ds := new(syntax.DeclStmt)
	ds.SetPos(pos)
	ds.DeclList = []syntax.Decl{vd}
	return ds
}

// propagateKeep reports whether the success value held in ordinary
// (the corresponding left-hand side expression of the propagation
// statement) can be returned as result i of the enclosing routine
// (GORE Rule A: preserve assignable success values).
func (check *Checker) propagateKeep(ordinary syntax.Expr, dst Type) bool {
	if name, _ := syntax.Unparen(ordinary).(*syntax.Name); name != nil {
		if name.Value == "_" {
			return false
		}
		obj, _ := check.lookup(name.Value).(*Var)
		if obj == nil || obj.typ == nil || !isValid(obj.typ) {
			return false
		}
		return AssignableTo(obj.typ, dst)
	}
	// Non-name left-hand side expressions (only possible with "=")
	// carry their type in the type information recorded by the
	// assignment.
	var lt Type
	if tv := ordinary.GetTypeInfo(); tv.Type != nil {
		lt = tv.Type
	} else if tv, ok := check.Types[ordinary]; ok {
		lt = tv.Type
	}
	if lt == nil || !isValid(lt) {
		return false
	}
	return AssignableTo(lt, dst)
}

// isBlankExpr reports whether e is the blank identifier, possibly
// parenthesized.
func isBlankExpr(e syntax.Expr) bool {
	name, _ := syntax.Unparen(e).(*syntax.Name)
	return name != nil && name.Value == "_"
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
func (check *Checker) goreBlankAssign(s *syntax.AssignStmt, lhs []syntax.Expr, rhs syntax.Expr, misplaced bool) {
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
	origRhs := []syntax.Expr{rhs}
	if s.Op == syntax.Def {
		check.shortVarDeclPrechecked(s.Pos(), lhs, origRhs, rhsList, commaOk, top)
	} else {
		check.assignVarsMulti(lhs, origRhs, rhsList, commaOk)
	}
}

// propagateBlankAssign lowers an assignment whose final blank target
// was recognized as an error-producing GORE propagation target. The
// right-hand side operands in rhsList have already been checked once;
// delayed actions created by that check start at index top.
func (check *Checker) propagateBlankAssign(s *syntax.AssignStmt, ordinary []syntax.Expr, rhs syntax.Expr, rhsList []*operand, commaOk bool, top int) {
	pos := s.Pos()

	// Record the original blank marker as a blank definition for tools.
	if origLhs := syntax.UnpackListExpr(s.Lhs); len(origLhs) > 0 {
		if name, _ := syntax.Unparen(origLhs[len(origLhs)-1]).(*syntax.Name); name != nil && name.Value == "_" {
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
	if s.Op == syntax.Def && len(ordinary) > 0 {
		hasNew := false
		skip := false
		seen := make(map[string]bool, len(ordinary))
		for _, e := range ordinary {
			name, _ := e.(*syntax.Name)
			if name == nil {
				skip = true // reported by the assignment below
				break
			}
			if name.Value == "_" {
				continue
			}
			if seen[name.Value] {
				skip = true // reported by the assignment below
				break
			}
			seen[name.Value] = true
			if check.scope.Lookup(name.Value) == nil {
				hasNew = true
			}
		}
		if !skip && !hasNew {
			check.softErrorf(s, NoNewVar, "no new variables on left side of :=")
		}
	}

	hidden := syntax.NewName(pos, check.hiddenVarName("err"))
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
	var lhs []syntax.Expr
	if len(ordinary) == 0 && len(rhsList) > 1 {
		for k := 1; k < len(rhsList); k++ {
			lhs = append(lhs, syntax.NewName(pos, "_"))
		}
	}
	lhs = append(lhs, ordinary...)
	lhs = append(lhs, hidden)

	assign := new(syntax.AssignStmt)
	assign.SetPos(pos)
	assign.Op = s.Op
	assign.Lhs = listOrSingleExpr(pos, lhs)
	assign.Rhs = rhs

	origRhs := []syntax.Expr{rhs}
	switch {
	case s.Op != syntax.Def:
		// The hidden variable must exist before a regular assignment.
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Value, cerr), pos)
		check.assignVarsMulti(lhs, origRhs, rhsList, commaOk)
	case len(ordinary) > 0:
		// The short variable declaration declares the hidden variable
		// together with the ordinary targets.
		check.shortVarDeclPrechecked(pos, lhs, origRhs, rhsList, commaOk, top)
	default:
		// "_ := f()": declare the hidden variable directly, like "? := f()".
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Value, cerr), pos)
	}

	// The type of the propagated error is the type of the hidden
	// variable, as set above or assigned by the assignment.
	if obj, _ := check.lookup(hidden.Value).(*Var); obj != nil && obj.typ != nil {
		cerr = obj.typ
	}
	s.Lowered = check.finishPropagate(s, ordinary, hidden, cerr, lower, assign, n)
}

// finishPropagate validates the propagated error type against the
// enclosing routine and builds the assignment, optional hidden zero
// variables, error check, and implicit return statements. It is shared
// by PropagateStmt and blank-target propagation.
func (check *Checker) finishPropagate(at poser, ordinary []syntax.Expr, hidden *syntax.Name, cerr Type, lower bool, assign *syntax.AssignStmt, n int) []syntax.Stmt {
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

	lowered := make([]syntax.Stmt, 0, 4)
	lowered = append(lowered, assign)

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
		results := make([]syntax.Expr, 0, n)
		var zeros []*syntax.Name
		for i := 0; i < n; i++ {
			if i == n-1 {
				results = append(results, hidden)
				continue
			}
			dst := sig.results.At(i).Type()
			var keep syntax.Expr
			if i < len(ordinary) && check.propagateKeep(ordinary[i], dst) {
				keep = ordinary[i]
			} else {
				// A fresh hidden variable of the result type
				// holds the zero value; it is declared without
				// initializer and read (never assigned) by the
				// generated return.
				z := syntax.NewName(pos, check.hiddenVarName("zero"))
				check.declare(check.scope, z, newVar(LocalVar, pos, check.pkg, z.Value, dst), pos)
				zeros = append(zeros, z)
				keep = z
			}
			results = append(results, keep)
		}
		if len(zeros) > 0 {
			lowered = append(lowered, varDeclStmt(pos, zeros))
		}

		// if hidden != nil { return results } -- for error types
		// that cannot be nil the condition is always true.
		var cond syntax.Expr
		if hasNil(cerr) {
			op := new(syntax.Operation)
			op.SetPos(pos)
			op.Op = syntax.Neq
			op.X = hidden
			op.Y = syntax.NewName(pos, "nil")
			cond = op
		} else {
			cond = syntax.NewName(pos, "true")
		}

		ret := new(syntax.ReturnStmt)
		ret.SetPos(pos)
		ret.Results = listOrSingleExpr(pos, results)

		then := new(syntax.BlockStmt)
		then.SetPos(pos)
		then.Rbrace = pos
		then.List = []syntax.Stmt{ret}

		ifStmt := new(syntax.IfStmt)
		ifStmt.SetPos(pos)
		ifStmt.Cond = cond
		ifStmt.Then = then

		check.stmt(0, ifStmt)
		lowered = append(lowered, ifStmt)
	} else {
		// Mark the hidden variable as used so that it does not
		// produce a spurious "declared and not used" error that
		// would leak its name.
		check.use(hidden)
	}
	return lowered
}

// propagateStmt typechecks the GORE propagation statement s and, if
// possible, lowers it into an assignment (defining a fresh hidden
// error variable), an error check, and an implicit return. The
// lowered statements are stored in s.Lowered. If propagation is not
// applicable an error is reported; the assignment is always lowered
// so that no follow-on errors are produced.
func (check *Checker) propagateStmt(s *syntax.PropagateStmt) {
	pos := s.Pos()

	// Collect the ordinary left-hand side expressions; the parser
	// already excluded the propagation marker.
	var ordinary []syntax.Expr
	if s.Lhs != nil {
		ordinary = syntax.UnpackListExpr(s.Lhs)
	}

	// Propagation operates on a single expression (a call) whose final
	// result is the error.
	if len(syntax.UnpackListExpr(s.Rhs)) != 1 {
		check.error(s, InvalidPropagate, "propagation requires a single expression")
		check.use(s.Rhs)
		return
	}

	// The "=" form requires at least one ordinary variable on the
	// left-hand side; a bare "? = f()" is not part of the GORE syntax.
	if s.Op != syntax.Def && len(ordinary) == 0 {
		check.error(s, InvalidPropagate, "propagation with = requires at least one variable")
		check.multiExpr(s.Rhs, false)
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
	if s.Op == syntax.Def && len(ordinary) > 0 {
		hasNew := false
		skip := false
		seen := make(map[string]bool, len(ordinary))
		for _, e := range ordinary {
			name, _ := e.(*syntax.Name)
			if name == nil {
				skip = true // reported by the assignment below
				break
			}
			if name.Value == "_" {
				continue
			}
			if seen[name.Value] {
				skip = true // reported by the assignment below
				break
			}
			seen[name.Value] = true
			if check.scope.Lookup(name.Value) == nil {
				hasNew = true
			}
		}
		if !skip && !hasNew {
			check.softErrorf(s, NoNewVar, "no new variables on left side of :=")
		}
	}

	// Create the fresh hidden error variable.
	hidden := syntax.NewName(pos, check.hiddenVarName("err"))

	// The number of right-hand side values is not always known before
	// the right-hand side is checked: for "=" the hidden variable must
	// already exist (with its type) when the assignment is checked,
	// and for "? := f()" (no ordinary variables) the left-hand side
	// must be padded with blank variables to match the right-hand
	// side, because the hidden variable only accounts for the final
	// result. In both cases the right-hand side is checked here first;
	// the assignment below checks it again for "=", while for
	// "? := f()" it is only emitted for the writer.
	var rhsList []*operand
	rhsChecked := false
	if s.Op != syntax.Def || len(ordinary) == 0 {
		rhsList, _ = check.multiExpr(s.Rhs, s.Op != syntax.Def && len(ordinary) == 1)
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

	// Build the full left-hand side: blank variables pad "? := f()"
	// so that it matches the number of right-hand side values (the
	// hidden error variable always corresponds to the final result).
	var blanks []syntax.Expr
	if s.Op == syntax.Def && len(rhsList) > 1 {
		for k := 1; k < len(rhsList); k++ {
			blanks = append(blanks, syntax.NewName(pos, "_"))
		}
	}
	lhs := make([]syntax.Expr, 0, len(blanks)+len(ordinary)+1)
	lhs = append(lhs, blanks...)
	lhs = append(lhs, ordinary...)
	lhs = append(lhs, hidden)

	// The hidden variable exists before the assignment for "=" and
	// for "? := f()" (both declared above with the type just derived);
	// for ":=" with ordinary variables the assignment declares it.
	checkAssign := true
	if rhsChecked {
		check.declare(check.scope, hidden, newVar(LocalVar, pos, check.pkg, hidden.Value, cerr), pos)
		checkAssign = s.Op != syntax.Def
	}

	// Typecheck the assignment (the right-hand side is evaluated
	// exactly once at run time, here).
	assign := new(syntax.AssignStmt)
	assign.SetPos(pos)
	assign.Op = s.Op
	assign.Lhs = listOrSingleExpr(pos, lhs)
	assign.Rhs = s.Rhs
	if checkAssign {
		check.stmt(0, assign)
	}

	// The type of the propagated error is the type of the hidden
	// variable, as set above or assigned by the assignment.
	if obj, _ := check.lookup(hidden.Value).(*Var); obj != nil && obj.typ != nil {
		cerr = obj.typ
	}
	s.Lowered = check.finishPropagate(s, ordinary, hidden, cerr, lower, assign, n)
}
