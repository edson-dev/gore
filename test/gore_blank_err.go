// errorcheck -gore

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test rejection of invalid GORE propagation through a trailing blank
// assignment target when the compiler is run with -gore.

package p

func one() (int, error)        { return 1, nil }
func only() error              { return nil }
func twoInts() (int, int)      { return 1, 2 }
func boolPair() (string, bool) { return "s", true }

// Propagation in a function with no results.
func noResults() {
	x, _ := one() // ERROR "cannot propagate: enclosing routine has no results"
	_ = x
}

func noResultsDiscard() {
	_ = only() // ERROR "cannot propagate: enclosing routine has no results"
}

// Final result of the enclosing function cannot hold error.
func badSlot() (int, int) {
	x, _ := one() // ERROR "cannot propagate: cannot use error as int in return"
	return x, 0
}

func badSlotOnly() int {
	_ = only() // ERROR "cannot propagate: cannot use error as int in return"
	return 0
}

// The hidden error variable does not make ":=" declare a new variable.
func noNew() (int, error) {
	x := 0
	x, _ := one() // ERROR "no new variables on left side of :="
	return x, nil
}

func onlyBlank() (int, error) {
	_, _ := one() // ERROR "no new variables on left side of :="
	return 0, nil
}

// Propagation is not allowed in a simple-statement context.
func misplacedIf() (int, error) {
	if x, _ := one(); x > 0 { // ERROR "propagation statement not allowed here"
		return x, nil
	}
	return 0, nil
}

func misplacedFor() (int, error) {
	for x, _ := one(); x > 0; { // ERROR "propagation statement not allowed here"
		break
	}
	return 0, nil
}

func misplacedSwitch() (int, error) {
	switch x, _ := one(); x { // ERROR "propagation statement not allowed here"
	case 1:
		return x, nil
	}
	return 0, nil
}

func misplacedPost() (int, error) {
	var x int
	for ; ; x, _ = one() { // ERROR "propagation statement not allowed here"
		break
	}
	return x, nil
}

func misplacedSelect(ch chan error) error {
	select {
	case _ = <-ch: // ERROR "propagation statement not allowed here"
	}
	return nil
}

// Non-error final results fall back to ordinary Go blank assignments.
func fallbackBool() (string, bool) {
	s, _ := boolPair()
	return s, true
}

func fallbackInts() int {
	x, _ := twoInts()
	return x
}

func fallbackCommaOk(m map[string]int) int {
	v, _ := m["k"]
	return v
}

// Untyped nil is not an error result, so this is a normal Go error.
func nilValue() error {
	_ = nil // ERROR "use of untyped nil in assignment to _ identifier"
	return nil
}
