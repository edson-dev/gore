// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Ordinary Go builds must continue to treat a trailing blank
// assignment target as a discarded value, ignoring any error result.

package main

import (
	"errors"
	"fmt"
	"iter"
	"os"
)

var failed int
var calls int

func fail(name, format string, args ...any) {
	failed++
	fmt.Printf("FAIL %s: ", name)
	fmt.Printf(format+"\n", args...)
}

func pair(ok bool) (int, error) {
	calls++
	if ok {
		return 7, nil
	}
	return 5, errors.New("boom")
}

func onlyErr(ok bool) error {
	calls++
	if ok {
		return nil
	}
	return errors.New("only failed")
}

func boolPair(ok bool) (string, bool) {
	if ok {
		return "yes", true
	}
	return "no", false
}

func twoInts() (int, int) { return 11, 22 }

func useDef(ok bool) int {
	v, _ := pair(ok)
	return v
}

func useAssign(ok bool) int {
	var v int
	v, _ = pair(ok)
	return v
}

func useDiscard(ok bool) int {
	_ = onlyErr(ok)
	return 1
}

func useTwoBlanks(ok bool) int {
	_, _ = pair(ok)
	return 2
}

func useBool(ok bool) (string, bool) {
	s, _ := boolPair(ok)
	return s, ok
}

func useMap(m map[string]int) int {
	v, _ := m["a"]
	return v
}

func useAssertion(x any) int {
	n, _ := x.(int)
	return n
}

func useRecv(ch <-chan int) int {
	v, _ := <-ch
	return v
}

func useNonErrorFinal() int {
	x, _ := twoInts()
	return x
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

func rangeNormal(ok bool) int {
	total := 0
	for v := range countUp(5) {
		x, _ := pair(ok)
		total += x + v
	}
	return total
}

func selectNormal(ch chan error) error {
	select {
	case _ = <-ch:
	}
	return nil
}

func main() {
	if got := useDef(true); got != 7 {
		fail("useDef true", "got %d", got)
	}
	if got := useDef(false); got != 5 {
		fail("useDef false", "got %d, want 5", got)
	}
	if got := useAssign(true); got != 7 {
		fail("useAssign true", "got %d", got)
	}
	if got := useAssign(false); got != 5 {
		fail("useAssign false", "got %d, want 5", got)
	}
	if got := useDiscard(false); got != 1 {
		fail("useDiscard", "got %d", got)
	}
	if got := useTwoBlanks(false); got != 2 {
		fail("useTwoBlanks", "got %d", got)
	}
	if s, b := useBool(true); s != "yes" || !b {
		fail("useBool true", "got (%q, %v)", s, b)
	}
	if s, b := useBool(false); s != "no" || b {
		fail("useBool false", "got (%q, %v)", s, b)
	}
	if got := useMap(map[string]int{"a": 12}); got != 12 {
		fail("useMap", "got %d", got)
	}
	if got := useMap(map[string]int{}); got != 0 {
		fail("useMap missing", "got %d", got)
	}
	if got := useAssertion("x"); got != 0 {
		fail("useAssertion", "got %d", got)
	}
	ch := make(chan int, 1)
	ch <- 33
	if got := useRecv(ch); got != 33 {
		fail("useRecv", "got %d", got)
	}
	if got := useNonErrorFinal(); got != 11 {
		fail("useNonErrorFinal", "got %d", got)
	}
	if got := rangeNormal(true); got != 45 {
		fail("rangeNormal true", "got %d, want 45", got)
	}
	if got := rangeNormal(false); got != 35 {
		fail("rangeNormal false", "got %d, want 35", got)
	}
	ech := make(chan error, 1)
	ech <- errors.New("ignored")
	if err := selectNormal(ech); err != nil {
		fail("selectNormal", "got %v", err)
	}

	calls = 0
	if got := useDef(true); got != 7 || calls != 1 {
		fail("evalOnce", "got %d, calls %d", got, calls)
	}

	if failed > 0 {
		fmt.Printf("\n%d test(s) FAILED\n", failed)
		os.Exit(1)
	}
}
