// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// GORE (Go With Return Error) propagation statements.

package gore

type myErr struct{}

func (myErr) Error() string { return "myErr" }

func one() (int, error)                 { return 1, nil }
func two() (string, int, error)         { return "s", 2, nil }
func onlyErr() error                    { return nil }
func fails() (int, error)               { return 0, myErr{} }
func bad() (int, int)                   { return 1, 2 }
func strict() (int, myErr)              { return 1, myErr{} }
func strErr() (string, error)           { return "s", nil }
func returnsStrict() (int, myErr)       { return 0, myErr{} }
func multi() (string, int, error)       { return "", 0, nil }
func multiStrict() (string, int, myErr) { return "", 0, myErr{} }

// Valid propagation forms.
func ok1() (int, error) {
	v, ? := one()
	return v, nil
}

func ok2() (int, error) {
	var v int
	v, ? = one()
	return v, nil
}

func ok3() (string, int, error) {
	s, i, ? := two()
	return s, i, nil
}

func ok4() (string, int, error) {
	? := two()
	return "", 0, nil
}

func ok5() error {
	? := onlyErr()
	return nil
}

func ok6() (int, error) {
	// error-only callee with an extra enclosing result
	? := onlyErr()
	return 0, nil
}

func ok7() (int, error) {
	// incompatible success type is replaced by a typed zero value
	s, ? := strErr()
	_ = s
	return 0, nil
}

func ok8() (n int, err error) {
	// named results
	n, ? = one()
	return
}

func ok9() (int, myErr) {
	// non-nilable error type
	v, ? := strict()
	_ = v
	_, _ = returnsStrict()
	return 0, myErr{}
}

func ok10() (int, error) {
	// error propagation in a nested block and loop
	for i := 0; i < 3; i++ {
		v, ? := one()
		if v > 0 {
			return v, nil
		}
	}
	{
		v, ? := one()
		_ = v
	}
	return 0, nil
}

func ok11() (string, int, error) {
	// keep compatible values from a multi-result callee, zero the rest
	s, i, ? := multi()
	return s, i, nil
}

func ok12() (string, int, myErr) {
	s, i, ? := multiStrict()
	return s, i, myErr{}
}

func ok13() (int, error) {
	// assignment form with a blank target
	_, ? = one()
	return 0, nil
}

// Invalid propagation forms.
func noResults() {
	x /* ERROR "cannot propagate: enclosing routine has no results" */, ? := one()
	_ = x
}

func badSlot() (int, int) {
	x /* ERROR "cannot propagate: cannot use error as int in return" */, ? := one()
	return x, 0
}

func badCallee() (int, error) {
	x /* ERROR "cannot propagate: int does not implement error" */, ? := bad()
	return x, nil
}

func misplaced() (int, error) {
	if x /* ERROR "propagation statement not allowed here" */, ? := one(); x > 0 {
		return x, nil
	}
	return 0, nil
}

func bareAssign() (int, error) {
	? /* ERROR "propagation with = requires at least one variable" */ = one()
	return 0, nil
}

func blankDefine() (int, error) {
	_ /* ERROR "no new variables on left side of :=" */, ? := one()
	return 0, nil
}

func mismatch() (int, error) {
	x, y, ? := one /* ERROR "assignment mismatch: 3 variables but one returns 2 values" */ ()
	return x + y, nil
}

func commaOk(m map[string]string) (string, error) {
	v /* ERROR "cannot propagate: bool does not implement error" */, ? := m["k"]
	return v, nil
}

func nilValue() (int, error) {
	? /* ERROR "cannot propagate: nil does not implement error" */ := nil
	return 0, nil
}
