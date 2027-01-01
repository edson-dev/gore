// errorcheck

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test rejection of invalid GORE (Go With Return Error) propagation statements.

package p

import "errors"

// no results in enclosing function -> InvalidPropagate
func noResults() {
	x, ? := twoValues() // ERROR "cannot propagate: enclosing routine has no results"
	_ = x
}

// last result of enclosing function is not error-compatible -> InvalidPropagate
func badSlot() (int, int) {
	x, ? := twoValues() // ERROR "cannot propagate: cannot use error as int in return"
	return x, 0
}

// callee's final result does not implement error -> InvalidPropagate
func badCallee() (int, error) {
	x, ? := notAnError() // ERROR "cannot propagate: int does not implement error"
	return x, nil
}

// misplaced propagation (if initializer) -> MisplacedPropagate
func misplaced() (int, error) {
	if x, ? := twoValues(); x > 0 { // ERROR "propagation statement not allowed here"
		return x, nil
	}
	return 0, nil
}

// bare "? = f()" -> InvalidPropagate
func bareAssign() (int, error) {
	? = twoValues() // ERROR "propagation with = requires at least one variable"
	return 0, nil
}

// blank is not a new variable -> NoNewVar
func blankDefine() (int, error) {
	_, ? := twoValues() // ERROR "no new variables on left side of :="
	return 0, nil
}

// assignment count mismatch -> error
func mismatch() (int, error) {
	x, y, ? := twoValues() // ERROR "assignment mismatch: 3 variables but twoValues returns 2 values"
	return x + y, nil
}

// comma-ok gives the hidden variable a bool -> does not implement error
func commaOk(m map[string]string) (string, error) {
	v, ? := m["k"] // ERROR "cannot propagate: bool does not implement error"
	return v, nil
}

// nil does not implement error -> InvalidPropagate
func nilValue() (int, error) {
	? := nil // ERROR "cannot propagate: nil does not implement error"
	return 0, nil
}

func twoValues() (int, error) {
	return 1, errors.New("e")
}

func notAnError() (int, int) {
	return 1, 2
}
