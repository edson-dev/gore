// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// End-to-end test of GORE (Go With Return Error) propagation statements.

package main

import (
	"errors"
	"fmt"
	"iter"
	"os"
)

var failed int

func fail(name string, format string, args ...any) {
	failed++
	fmt.Printf("FAIL %s: ", name)
	fmt.Printf(format+"\n", args...)
}

// ---- helpers ----

type User struct {
	Name string
}

var order []string
var calls int

func findUser(ok bool) (*User, error) {
	order = append(order, "find")
	if ok {
		return &User{Name: "alice"}, nil
	}
	return nil, errors.New("not found")
}

// error-only callee
func check(ok bool) error {
	order = append(order, "check")
	if ok {
		return nil
	}
	return errors.New("check failed")
}

// multi-result callee (Rule C source)
func data(ok bool) (string, int, error) {
	if ok {
		return "hi", 42, nil
	}
	return "", 0, errors.New("data failed")
}

// two-result callee returning an incompatible first value (string)
func strData(ok bool) (string, error) {
	if ok {
		return "x", nil
	}
	return "", errors.New("str fail")
}

// Rule A: partial non-nil success value carried with an error
func partial() (int, error) {
	return 7, errors.New("partial failure")
}

func countOK() (int, error) {
	calls++
	return 5, nil
}

func countFail() (int, error) {
	calls++
	return 0, errors.New("count fail")
}

func findCount(ok bool) (int, error) {
	if ok {
		return 11, nil
	}
	return 0, errors.New("named fail")
}

// non-nilable error type
type strictErr struct{ msg string }

func (e strictErr) Error() string { return e.msg }

func strict(ok bool) (int, strictErr) {
	if ok {
		return 1, strictErr{}
	}
	return 0, strictErr{msg: "boom"}
}

type point struct {
	X, Y int
}

func getPoint(ok bool) (point, error) {
	if ok {
		return point{X: 3, Y: 4}, nil
	}
	return point{}, errors.New("no point")
}

type val struct{ n int }

func (v *val) String() string { return fmt.Sprintf("val(%d)", v.n) }

func getVal(ok bool) (*val, error) {
	if ok {
		return &val{n: 8}, nil
	}
	return nil, errors.New("no val")
}

func getStringer(ok bool) (fmt.Stringer, error) {
	v, ? := getVal(ok)
	return v, nil
}

type loader struct{ base int }

func (l *loader) add(ok bool) (int, error) {
	v, ? := countOK()
	if !ok {
		return 0, errors.New("add fail")
	}
	return l.base + v, nil
}

// ---- GORE tests ----

// Rule A: assignable success value must be preserved on error.
func usePartial() (int, error) {
	v, ? := partial()
	return v + 100, nil // not reached on error
}

// Basic := propagation with nilable error.
func getUser(ok bool) (*User, error) {
	u, ? := findUser(ok)
	return u, nil // not reached on error
}

// Rule A for multiple results: s and i are assignable to (string, int).
func getData(ok bool) (string, int, error) {
	s, i, ? := data(ok)
	return s, i, nil // reached only on success
}

// Rule C: no ordinary LHS -> success positions get typed zero values.
func zeros(ok bool) (string, int, error) {
	? := data(ok)
	return "sentinel", -1, nil // reached only on success
}

// Rule B: incompatible first return value (string success -> *User result)
func getUserAs(ok bool) (*User, error) {
	name, ? := strData(ok)
	return &User{Name: name}, nil // reached only on success
}

// "=" form with pre-declared target (error path).
func assignForm() (int, error) {
	var v int
	v, ? = partial()
	return 0, nil // not reached on error
}

// "=" form success path.
func assignOK() (int, error) {
	var v int
	v, ? = countOK()
	return v + 1, nil
}

// error-only callee -> (string, error)
func greet() (string, error) {
	? := check(false)
	return "unreachable", nil
}

func greetOK() (string, error) {
	? := check(true)
	return "hello", nil
}

// error-only callee, enclosing returns only error
func onlyError() error {
	? := check(true) // success: falls through
	return nil
}

func onlyErrorFail() error {
	? := check(false) // error: propagated
	return nil
}

// no ordinary LHS: success falls through, error returns zero of int
func noOrdinaryOK() (int, error) {
	? := countOK()
	return 99, nil
}

func noOrdinaryFail() (int, error) {
	? := countFail()
	return 99, nil
}

// RHS evaluated exactly once; success value preserved.
func evalOrder() (int, error) {
	calls = 0
	v, ? := countOK()
	if calls != 1 {
		return 0, fmt.Errorf("RHS evaluated %d times", calls)
	}
	return v, nil
}

// Multiple propagations in one function: fresh hidden variables.
func multi() (int, error) {
	a, ? := countOK()
	b, ? := countOK()
	_, ? = countFail() // propagates with a=5, b=5
	return a + b, nil
}

// named results
func named(ok bool) (n int, err error) {
	n, ? = findCount(ok)
	return
}

// non-nilable error type: always propagates (never nil), so the
// statements after the propagation are unreachable on both paths.
func useStrict(ok bool) (int, strictErr) {
	v, ? := strict(ok)
	return v + 100, strictErr{} // unreachable: strictErr is never nil
}

func countSeq(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

// propagation inside a range-over-func loop
func rangeProp(ok bool) (int, error) {
	total := 0
	for v := range countSeq(3) {
		x, ? := findCount(ok)
		total += x + v
	}
	return total, nil
}

// propagation in a loop
func loopProp() (int, error) {
	total := 0
	for i := 0; i < 3; i++ {
		v, ? := countOK()
		total += v
	}
	return total, nil
}

// propagation directly after another statement (lowered sequence)
func sequence() (int, error) {
	x := 1
	v, ? := countOK()
	return x + v, nil
}

// struct return value
func usePoint(ok bool) (point, error) {
	p, ? := getPoint(ok)
	return p, nil
}

// nested function literal: each function has its own hidden variables
func nested(ok bool) (int, error) {
	v, ? := countOK()
	fn := func() (int, error) {
		w, ? := countOK()
		return w, nil
	}
	w, err := fn()
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("nested fail")
	}
	return v + w, nil
}

// variable named err and a parameter do not collide with hidden variables
func shadow(err error) (int, error) {
	v, ? := countOK()
	return v, err
}

// multiple propagations with all success values preserved
func chained() (int, error) {
	a, ? := countOK()
	b, ? := countOK()
	return a + b, nil
}

// ---- runner ----

func main() {
	// Rule A preservation: 7 must come back, not 0.
	v, err := usePartial()
	if v != 7 || err == nil || err.Error() != "partial failure" {
		fail("ruleA", "got (%d, %v), want (7, partial failure)", v, err)
	}

	// success path
	u, err := getUser(true)
	if u == nil || u.Name != "alice" || err != nil {
		fail("getUser success", "got (%v, %v)", u, err)
	}

	// error path
	u, err = getUser(false)
	if u != nil || err == nil || err.Error() != "not found" {
		fail("getUser error", "got (%v, %v)", u, err)
	}

	// Rule A: s, i preserved on success
	s, i, err := getData(true)
	if s != "hi" || i != 42 || err != nil {
		fail("getData success", "got (%q, %d, %v)", s, i, err)
	}

	// Rule C: no ordinary LHS -> zeros on error
	s, i, err = zeros(false)
	if s != "" || i != 0 || err == nil || err.Error() != "data failed" {
		fail("ruleC zeros", "got (%q, %d, %v), want (\"\", 0, data failed)", s, i, err)
	}

	// Rule C success falls through
	s, i, err = zeros(true)
	if s != "sentinel" || i != -1 || err != nil {
		fail("ruleC success", "got (%q, %d, %v)", s, i, err)
	}

	// Rule B: string success value into *User position -> nil zero
	p, err := getUserAs(false)
	if p != nil || err == nil || err.Error() != "str fail" {
		fail("ruleB", "got (%v, %v), want (nil, str fail)", p, err)
	}

	// Rule B success path
	p, err = getUserAs(true)
	if p == nil || p.Name != "x" || err != nil {
		fail("ruleB success", "got (%v, %v)", p, err)
	}

	// "=" form error path: 7 preserved
	v2, err := assignForm()
	if v2 != 7 || err == nil || err.Error() != "partial failure" {
		fail("assignForm", "got (%d, %v), want (7, partial failure)", v2, err)
	}

	// "=" form success path
	v2, err = assignOK()
	if v2 != 6 || err != nil {
		fail("assignOK", "got (%d, %v), want (6, nil)", v2, err)
	}

	// error-only callee -> (string, error)
	g, err := greet()
	if g != "" || err == nil || err.Error() != "check failed" {
		fail("greet", "got (%q, %v), want (\"\", check failed)", g, err)
	}

	// error-only callee success
	g, err = greetOK()
	if g != "hello" || err != nil {
		fail("greetOK", "got (%q, %v)", g, err)
	}

	// error-only callee, enclosing returns only error
	if err := onlyError(); err != nil {
		fail("onlyError", "%v", err)
	}
	err = onlyErrorFail()
	if err == nil || err.Error() != "check failed" {
		fail("onlyErrorFail", "got %v", err)
	}

	// no ordinary LHS
	b, err := noOrdinaryOK()
	if b != 99 || err != nil {
		fail("noOrdinaryOK", "got (%d, %v), want (99, nil)", b, err)
	}
	b, err = noOrdinaryFail()
	if b != 0 || err == nil || err.Error() != "count fail" {
		fail("noOrdinaryFail", "got (%d, %v), want (0, count fail)", b, err)
	}

	// RHS once + Rule A
	ev, err := evalOrder()
	if ev != 5 || err != nil {
		fail("evalOrder", "got (%d, %v), want (5, nil)", ev, err)
	}

	// multiple propagations: fresh hidden vars; error carries on
	m, err := multi()
	if m != 0 || err == nil || err.Error() != "count fail" {
		fail("multi", "got (%d, %v)", m, err)
	}

	// named results success
	n, err := named(true)
	if n != 11 || err != nil {
		fail("named success", "got (%d, %v)", n, err)
	}
	// named results failure
	n, err = named(false)
	if n != 0 || err == nil || err.Error() != "named fail" {
		fail("named failure", "got (%d, %v), want (0, named fail)", n, err)
	}

	// non-nilable error always propagates
	sv, serr := useStrict(false)
	if sv != 0 || serr.msg != "boom" {
		fail("strict", "got (%d, %v)", sv, serr)
	}
	sv, serr = useStrict(true)
	if sv != 1 || serr.msg != "" {
		fail("strict success", "got (%d, %v), want (1, zero strictErr)", sv, serr)
	}

	// loop
	lp, err := loopProp()
	if lp != 15 || err != nil {
		fail("loopProp", "got (%d, %v), want (15, nil)", lp, err)
	}

	// range-over-func loop: propagation exits the enclosing function
	rp, err := rangeProp(true)
	if rp != 36 || err != nil {
		fail("rangeProp success", "got (%d, %v), want (36, nil)", rp, err)
	}
	rp, err = rangeProp(false)
	if rp != 0 || err == nil || err.Error() != "named fail" {
		fail("rangeProp error", "got (%d, %v), want (0, named fail)", rp, err)
	}

	// sequence
	sq, err := sequence()
	if sq != 6 || err != nil {
		fail("sequence", "got (%d, %v), want (6, nil)", sq, err)
	}

	// struct return
	if p, err := usePoint(true); err != nil || p != (point{3, 4}) {
		fail("usePoint success", "got (%v, %v)", p, err)
	}
	if p, err := usePoint(false); err == nil || p != (point{}) || err.Error() != "no point" {
		fail("usePoint error", "got (%v, %v)", p, err)
	}

	// interface return via Rule A assignability
	if s, err := getStringer(true); err != nil || s == nil || s.String() != "val(8)" {
		fail("getStringer success", "got (%v, %v)", s, err)
	}
	if s, err := getStringer(false); err == nil || err.Error() != "no val" {
		fail("getStringer error", "got (%v, %v)", s, err)
	}

	// method with propagation
	l := &loader{base: 10}
	if v, err := l.add(true); err != nil || v != 15 {
		fail("method success", "got (%d, %v)", v, err)
	}
	if v, err := l.add(false); err == nil || v != 0 || err.Error() != "add fail" {
		fail("method error", "got (%d, %v)", v, err)
	}

	// nested function literal
	if v, err := nested(true); err != nil || v != 10 {
		fail("nested success", "got (%d, %v)", v, err)
	}
	if v, err := nested(false); err == nil || v != 0 || err.Error() != "nested fail" {
		fail("nested error", "got (%d, %v)", v, err)
	}

	// variable shadowing / collisions with user identifiers
	userErr := errors.New("user")
	if v, err := shadow(userErr); err != userErr || v != 5 {
		fail("shadow", "got (%d, %v)", v, err)
	}

	// multiple propagations, all values preserved
	if v, err := chained(); err != nil || v != 10 {
		fail("chained", "got (%d, %v)", v, err)
	}

	// order side effects from calls in getUser
	order = nil
	_, _ = getUser(false)
	if len(order) != 1 || order[0] != "find" {
		fail("side effects", "%v", order)
	}

	if failed > 0 {
		fmt.Printf("\n%d test(s) FAILED\n", failed)
		os.Exit(1)
	}
}
