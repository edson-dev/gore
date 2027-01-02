// run -gcflags=-gore

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// End-to-end test of GORE (Go With Return Error) propagation through a
// trailing blank assignment target when the compiler is run with -gore.

package main

import (
	"errors"
	"fmt"
	"iter"
	"os"
)

var failed int
var calls int
var order []string

func fail(name, format string, args ...any) {
	failed++
	fmt.Printf("FAIL %s: ", name)
	fmt.Printf(format+"\n", args...)
}

var errBoom = errors.New("boom")
var errOnly = errors.New("only failed")
var errThree = errors.New("three failed")

func pair(ok bool) (int, error) {
	calls++
	order = append(order, "pair")
	if ok {
		return 7, nil
	}
	return 5, errBoom // partial success value for Rule A
}

func onlyErr(ok bool) error {
	calls++
	order = append(order, "onlyErr")
	if ok {
		return nil
	}
	return errOnly
}

func three(ok bool) (string, int, error) {
	calls++
	order = append(order, "three")
	if ok {
		return "value", 42, nil
	}
	return "partial", 3, errThree
}

func boolPair(ok bool) (string, bool) {
	if ok {
		return "yes", true
	}
	return "no", false
}

func twoInts() (int, int) {
	return 11, 22
}

type strictErr struct{ msg string }

func (e strictErr) Error() string { return e.msg }

func strict(ok bool) (int, strictErr) {
	if ok {
		return 1, strictErr{}
	}
	return 9, strictErr{msg: "strict failed"}
}

func useDef(ok bool) (int, error) {
	v, _ := pair(ok)
	return v + 100, nil
}

func useAssign(ok bool) (int, error) {
	var v int
	v, _ = pair(ok)
	return v + 1, nil
}

func useDiscard(ok bool) error {
	_ = onlyErr(ok)
	return nil
}

func useDiscardMulti(ok bool) (string, error) {
	_ = pair(ok)
	return "continued", nil
}

func useDefineOnly(ok bool) (string, int, error) {
	_ := three(ok)
	return "after", 1, nil
}

func useThreeAssign(ok bool) (string, error) {
	var s string
	var i int
	s, i, _ = three(ok)
	_ = i
	return s, nil
}

func useLeadingBlank(ok bool) (int, error) {
	var i int
	_, i, _ = three(ok)
	return i, nil
}

func useTwoBlanks(ok bool) error {
	_, _ = pair(ok)
	return nil
}

func named(ok bool) (n int, err error) {
	n, _ = pair(ok)
	return
}

func evalOnce() (int, error) {
	calls = 0
	order = nil
	v, _ := pair(true)
	if calls != 1 || len(order) != 1 || order[0] != "pair" {
		return 0, fmt.Errorf("RHS evaluated %d times, order %v", calls, order)
	}
	return v, nil
}

func loopAndClosure(ok bool) (int, error) {
	total := 0
	for i := 0; i < 3; i++ {
		v, _ := pair(true)
		total += v
	}
	fn := func() (int, error) {
		v, _ := pair(ok)
		return v + 1, nil
	}
	return total + func() int {
		v, err := fn()
		if err != nil {
			return -1
		}
		return v
	}(), nil
}

func closureFail(ok bool) (int, error) {
	fn := func() (int, error) {
		v, _ := pair(ok)
		return v + 100, nil
	}
	return fn()
}

func useStrict(ok bool) (int, strictErr) {
	v, _ := strict(ok)
	return v + 100, strictErr{}
}

func useErrorVar() error {
	var e error = errBoom
	_ = e
	return nil
}

// Non-error final results remain ordinary Go blank assignments.
func useBool(ok bool) (string, bool) {
	s, _ := boolPair(ok)
	return s, ok
}

func useMap(m map[string]int, key string) int {
	v, _ := m[key]
	return v
}

func useAssertion(x any) (string, int) {
	s, _ := x.(string)
	n, _ := x.(int)
	return s, n
}

func useRecv(ch <-chan int) int {
	v, _ := <-ch
	return v
}

func useNonErrorFinal() int {
	x, _ := twoInts()
	return x
}

type worker struct{ base int }

func (w *worker) add(ok bool) (int, error) {
	v, _ := pair(ok)
	return w.base + v, nil
}

func countUp(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

func rangeNamed(ok bool) (total int, err error) {
	for v := range countUp(5) {
		x, _ := pair(ok)
		total += x + v
	}
	return total, nil
}

func rangeUnnamed(ok bool) (int, error) {
	total := 0
	for v := range countUp(5) {
		x, _ := pair(ok)
		total += x + v
	}
	return total, nil
}

func rangeDiscard(ok bool) (string, error) {
	for range countUp(3) {
		_ = onlyErr(ok)
	}
	return "done", nil
}

func ruleBBlank(ok bool) (int, error) {
	var x any
	x, _ = pair(ok)
	_ = x
	return 100, nil
}

type box struct {
	val  int
	anyv any
}

func selectorRuleA(ok bool) (int, error) {
	b := &box{}
	b.val, _ = pair(ok)
	return b.val + 1, nil
}

func selectorRuleB(ok bool) (int, error) {
	b := &box{}
	b.anyv, _ = pair(ok)
	return 100, nil
}

func indexRuleA(ok bool) (int, error) {
	a := []int{0}
	a[0], _ = pair(ok)
	return a[0] + 1, nil
}

func threeLeadingBlank(ok bool) (int, error) {
	_, x, _ := three(ok)
	return x + 1, nil
}

func genericPair[T any](v T, ok bool) (T, error) {
	if ok {
		return v, nil
	}
	return v, errBoom
}

func useGeneric(ok bool) (int, error) {
	v, _ := genericPair(9, ok)
	return v + 1, nil
}

type ptrErr struct{ msg string }

func (e *ptrErr) Error() string { return e.msg }

func genReturn[E error](ok bool, e E) (int, E) {
	if ok {
		var zero E
		return 42, zero
	}
	return 5, e
}

func genericPropagate[E interface {
	error
	~*ptrErr
}](ok bool, e E) (int, error) {
	v, _ := genReturn(ok, e)
	return v + 1, nil
}

func main() {
	v, err := useDef(true)
	if v != 107 || err != nil {
		fail("useDef success", "got (%d, %v), want (107, nil)", v, err)
	}
	v, err = useDef(false)
	if v != 5 || err != errBoom {
		fail("useDef failure", "got (%d, %v), want (5, boom)", v, err)
	}

	v, err = useAssign(true)
	if v != 8 || err != nil {
		fail("useAssign success", "got (%d, %v), want (8, nil)", v, err)
	}
	v, err = useAssign(false)
	if v != 5 || err != errBoom {
		fail("useAssign failure", "got (%d, %v), want (5, boom)", v, err)
	}

	if err := useDiscard(true); err != nil {
		fail("useDiscard success", "got %v", err)
	}
	if err := useDiscard(false); err != errOnly {
		fail("useDiscard failure", "got %v, want only failed", err)
	}

	s, err := useDiscardMulti(true)
	if s != "continued" || err != nil {
		fail("useDiscardMulti success", "got (%q, %v)", s, err)
	}
	s, err = useDiscardMulti(false)
	if s != "" || err != errBoom {
		fail("useDiscardMulti failure", "got (%q, %v), want (\"\", boom)", s, err)
	}

	s, i, err := useDefineOnly(true)
	if s != "after" || i != 1 || err != nil {
		fail("useDefineOnly success", "got (%q, %d, %v)", s, i, err)
	}
	s, i, err = useDefineOnly(false)
	if s != "" || i != 0 || err != errThree {
		fail("useDefineOnly failure", "got (%q, %d, %v), want (\"\", 0, three failed)", s, i, err)
	}

	s, err = useThreeAssign(true)
	if s != "value" || err != nil {
		fail("useThreeAssign success", "got (%q, %v)", s, err)
	}
	s, err = useThreeAssign(false)
	if s != "partial" || err != errThree {
		fail("useThreeAssign failure", "got (%q, %v), want (partial, three failed)", s, err)
	}

	i, err = useLeadingBlank(true)
	if i != 42 || err != nil {
		fail("useLeadingBlank success", "got (%d, %v)", i, err)
	}
	i, err = useLeadingBlank(false)
	if i != 0 || err != errThree {
		fail("useLeadingBlank failure", "got (%d, %v), want (0, three failed)", i, err)
	}

	if err := useTwoBlanks(true); err != nil {
		fail("useTwoBlanks success", "got %v", err)
	}
	if err := useTwoBlanks(false); err != errBoom {
		fail("useTwoBlanks failure", "got %v, want boom", err)
	}

	v, err = named(true)
	if v != 7 || err != nil {
		fail("named success", "got (%d, %v)", v, err)
	}
	v, err = named(false)
	if v != 5 || err != errBoom {
		fail("named failure", "got (%d, %v), want (5, boom)", v, err)
	}

	v, err = evalOnce()
	if err != nil || v != 7 {
		fail("evalOnce", "got (%d, %v)", v, err)
	}

	v, err = loopAndClosure(true)
	if v != 29 || err != nil { // 3*7 + (7+1)
		fail("loopAndClosure success", "got (%d, %v), want (29, nil)", v, err)
	}
	v, err = loopAndClosure(false)
	if v != 20 || err != nil { // 3*7 + (-1): closure failure handled inside
		fail("loopAndClosure failure", "got (%d, %v), want (20, nil)", v, err)
	}

	v, err = closureFail(true)
	if v != 107 || err != nil {
		fail("closureFail success", "got (%d, %v)", v, err)
	}
	v, err = closureFail(false)
	if v != 5 || err != errBoom {
		fail("closureFail failure", "got (%d, %v), want (5, boom)", v, err)
	}

	sv, serr := useStrict(false)
	if sv != 9 || serr.msg != "strict failed" {
		fail("useStrict failure", "got (%d, %v)", sv, serr)
	}
	sv, serr = useStrict(true)
	if sv != 1 || serr.msg != "" {
		fail("useStrict success", "got (%d, %v), want (1, zero strictErr)", sv, serr)
	}

	if err := useErrorVar(); err != errBoom {
		fail("useErrorVar", "got %v, want boom", err)
	}

	s, b := useBool(true)
	if s != "yes" || !b {
		fail("useBool true", "got (%q, %v)", s, b)
	}
	s, b = useBool(false)
	if s != "no" || b {
		fail("useBool false", "got (%q, %v)", s, b)
	}

	m := map[string]int{"a": 12}
	if got := useMap(m, "a"); got != 12 {
		fail("useMap hit", "got %d", got)
	}
	if got := useMap(m, "missing"); got != 0 {
		fail("useMap miss", "got %d", got)
	}

	as, an := useAssertion("text")
	if as != "text" || an != 0 {
		fail("useAssertion", "got (%q, %d), want (text, 0)", as, an)
	}

	ch := make(chan int, 2)
	ch <- 33
	if got := useRecv(ch); got != 33 {
		fail("useRecv", "got %d", got)
	}
	close(ch)
	if got := useRecv(ch); got != 0 {
		fail("useRecv closed", "got %d", got)
	}

	if got := useNonErrorFinal(); got != 11 {
		fail("useNonErrorFinal", "got %d", got)
	}

	w := &worker{base: 100}
	if got, err := w.add(true); got != 107 || err != nil {
		fail("worker success", "got (%d, %v)", got, err)
	}
	if got, err := w.add(false); got != 5 || err != errBoom {
		fail("worker failure", "got (%d, %v), want (5, boom)", got, err)
	}

	v, err = rangeNamed(true)
	if v != 45 || err != nil {
		fail("rangeNamed success", "got (%d, %v), want (45, nil)", v, err)
	}
	// On failure the propagated return uses Rule A: target x holds
	// the partial success value 5, while the loop accumulator total is
	// not returned.
	v, err = rangeNamed(false)
	if v != 5 || err != errBoom {
		fail("rangeNamed failure", "got (%d, %v), want (5, boom)", v, err)
	}

	v, err = rangeUnnamed(true)
	if v != 45 || err != nil {
		fail("rangeUnnamed success", "got (%d, %v), want (45, nil)", v, err)
	}
	v, err = rangeUnnamed(false)
	if v != 5 || err != errBoom {
		fail("rangeUnnamed failure", "got (%d, %v), want (5, boom)", v, err)
	}

	s, err = rangeDiscard(true)
	if s != "done" || err != nil {
		fail("rangeDiscard success", "got (%q, %v), want (\"done\", nil)", s, err)
	}
	s, err = rangeDiscard(false)
	if s != "" || err != errOnly {
		fail("rangeDiscard failure", "got (%q, %v), want (\"\", only failed)", s, err)
	}

	v, err = ruleBBlank(true)
	if v != 100 || err != nil {
		fail("ruleBBlank success", "got (%d, %v), want (100, nil)", v, err)
	}
	v, err = ruleBBlank(false)
	if v != 0 || err != errBoom {
		fail("ruleBBlank failure", "got (%d, %v), want (0, boom)", v, err)
	}

	v, err = selectorRuleA(true)
	if v != 8 || err != nil {
		fail("selectorRuleA success", "got (%d, %v), want (8, nil)", v, err)
	}
	v, err = selectorRuleA(false)
	if v != 5 || err != errBoom {
		fail("selectorRuleA failure", "got (%d, %v), want (5, boom)", v, err)
	}

	v, err = selectorRuleB(true)
	if v != 100 || err != nil {
		fail("selectorRuleB success", "got (%d, %v), want (100, nil)", v, err)
	}
	v, err = selectorRuleB(false)
	if v != 0 || err != errBoom {
		fail("selectorRuleB failure", "got (%d, %v), want (0, boom)", v, err)
	}

	v, err = indexRuleA(true)
	if v != 8 || err != nil {
		fail("indexRuleA success", "got (%d, %v), want (8, nil)", v, err)
	}
	v, err = indexRuleA(false)
	if v != 5 || err != errBoom {
		fail("indexRuleA failure", "got (%d, %v), want (5, boom)", v, err)
	}

	v, err = threeLeadingBlank(true)
	if v != 43 || err != nil {
		fail("threeLeadingBlank success", "got (%d, %v), want (43, nil)", v, err)
	}
	v, err = threeLeadingBlank(false)
	if v != 0 || err != errThree {
		fail("threeLeadingBlank failure", "got (%d, %v), want (0, three failed)", v, err)
	}

	v, err = useGeneric(true)
	if v != 10 || err != nil {
		fail("useGeneric success", "got (%d, %v), want (10, nil)", v, err)
	}
	v, err = useGeneric(false)
	if v != 9 || err != errBoom {
		fail("useGeneric failure", "got (%d, %v), want (9, boom)", v, err)
	}

	var nilPE *ptrErr
	v, err = genericPropagate(true, nilPE)
	if v != 43 || err != nil {
		fail("genericPropagate success", "got (%d, %v), want (43, nil)", v, err)
	}
	v, err = genericPropagate(false, &ptrErr{msg: "generic failed"})
	if v != 5 || err == nil || err.Error() != "generic failed" {
		fail("genericPropagate failure", "got (%d, %v), want (5, generic failed)", v, err)
	}

	if failed > 0 {
		fmt.Printf("\n%d test(s) FAILED\n", failed)
		os.Exit(1)
	}
}
