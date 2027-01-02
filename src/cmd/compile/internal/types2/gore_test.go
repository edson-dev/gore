// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2_test

import (
	"cmd/compile/internal/syntax"
	"strings"
	"testing"

	. "cmd/compile/internal/types2"
)

const goreBenchSrc = `package p

type errT struct{}

func (errT) Error() string { return "e" }

func one() (int, error)         { return 1, nil }
func two() (string, int, error) { return "s", 2, nil }
func onlyErr() error            { return nil }
func strict() (int, errT)       { return 1, errT{} }
func many() (int, int, error)   { return 1, 2, nil }
func strErr() (string, error)   { return "s", nil }

func f1() (int, error) {
	v, ? := one()
	return v, nil
}

func f2() (int, error) {
	var v int
	v, ? = one()
	return v, nil
}

func f3() (string, int, error) {
	s, i, ? := two()
	return s, i, nil
}

func f4() (string, int, error) {
	? := many()
	return "", 0, nil
}

func f5() error {
	? := onlyErr()
	return nil
}

func f6() (int, errT) {
	v, ? := strict()
	return v, errT{}
}

func f7() (int, error) {
	s, ? := strErr()
	_ = s
	return 0, nil
}

func f8() (n int, err error) {
	n, ? = one()
	return
}

func f9() (int, error) {
	total := 0
	for i := 0; i < 3; i++ {
		v, ? := one()
		total += v
	}
	a, ? := one()
	b, ? := one()
	return total + a + b, nil
}

func f10() (int, error) {
	_, ? = one()
	return 0, nil
}
`

func parseGoreBench(b *testing.B) *syntax.File {
	b.Helper()
	f, err := syntax.Parse(syntax.NewFileBase("p"), strings.NewReader(goreBenchSrc), nil, nil, 0)
	if err != nil {
		b.Fatal(err)
	}
	return f
}

func TestGoreTypeCheck(t *testing.T) {
	f, err := syntax.Parse(syntax.NewFileBase("p"), strings.NewReader(goreBenchSrc), nil, nil, 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	info := &Info{
		Defs: make(map[*syntax.Name]Object),
		Uses: make(map[*syntax.Name]Object),
	}
	conf := Config{}
	if _, err := conf.Check("p", []*syntax.File{f}, info); err != nil {
		t.Fatalf("Check: %v", err)
	}
	hidden := 0
	for name := range info.Defs {
		if strings.Contains(name.Value, "?") {
			hidden++
		}
	}
	if hidden == 0 {
		// Hidden variables are declared in scopes; find them via Uses.
		for name := range info.Uses {
			if strings.Contains(name.Value, "?") {
				hidden++
			}
		}
	}
	if hidden == 0 {
		t.Fatal("no hidden propagation variables recorded")
	}
}

const goreBlankSrc = `package p

type errT struct{}

func (errT) Error() string { return "e" }

func one() (int, error)         { return 1, nil }
func onlyErr() error            { return nil }
func two() (string, int, error) { return "s", 2, nil }
func boolPair() (string, bool)  { return "s", true }
func strict() (int, errT)       { return 1, errT{} }

func d1() (int, error) {
	v, _ := one()
	return v, nil
}

func d2() (int, error) {
	var v int
	v, _ = one()
	return v, nil
}

func d3() error {
	_ = onlyErr()
	return nil
}

func d4() error {
	_, _ = one()
	return nil
}

func d5() (string, int, error) {
	s, i, _ := two()
	return s, i, nil
}

func d6() (string, int, error) {
	_ := two()
	return "", 0, nil
}

func d7() (string, bool) {
	s, _ := boolPair()
	return s, true
}

func d8() (int, errT) {
	v, _ := strict()
	return v, errT{}
}

func d9() error {
	_ = errT{}
	return nil
}

func d10() (int, error) {
	v, _ := one()
	_ = v
	return 0, nil
}
`

const goreBlankOrdinarySrc = `package p

func one() (int, error)        { return 1, nil }
func onlyErr() error           { return nil }
func boolPair() (string, bool) { return "s", true }

func o1() (int, error) {
	v, _ := one()
	return v, nil
}

func o2() (int, error) {
	var v int
	v, _ = one()
	return v, nil
}

func o3() error {
	_ = onlyErr()
	return nil
}

func o4() error {
	_, _ = one()
	return nil
}

func o5() (string, bool) {
	s, _ := boolPair()
	return s, true
}
`

const goreBlankOnlySrc = `package p

func one() (int, error) { return 1, nil }
func onlyErr() error    { return nil }

func pad() (string, error) {
	_ = one()
	return "x", nil
}

func defineErrorOnly() error {
	_ := onlyErr()
	return nil
}
`

const goreBlankBadSrc = `package p

func one() (int, error) { return 1, nil }

func misplaced() (int, error) {
	if x, _ := one(); x > 0 {
		return x, nil
	}
	return 0, nil
}

func noResults() {
	x, _ := one()
	_ = x
}
`

func parseBlankSrc(t testing.TB, src string) *syntax.File {
	t.Helper()
	f, err := syntax.Parse(syntax.NewFileBase("p"), strings.NewReader(src), nil, nil, 0)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func checkBlankSrc(t testing.TB, src string, gore bool) (*Package, *Info, error) {
	t.Helper()
	f := parseBlankSrc(t, src)
	info := &Info{
		Defs:   make(map[*syntax.Name]Object),
		Uses:   make(map[*syntax.Name]Object),
		Scopes: make(map[syntax.Node]*Scope),
	}
	conf := Config{Gore: gore}
	pkg, err := conf.Check("p", []*syntax.File{f}, info)
	return pkg, info, err
}

func countBlankHidden(info *Info) (errVars, zeroVars int) {
	seen := make(map[*syntax.Name]bool)
	for name := range info.Defs {
		if seen[name] {
			continue
		}
		seen[name] = true
		switch {
		case strings.HasPrefix(name.Value, "?err"):
			errVars++
		case strings.HasPrefix(name.Value, "?zero"):
			zeroVars++
		}
	}
	return
}

func TestGoreBlankTypeCheck(t *testing.T) {
	// GORE disabled: ordinary Go blank assignments must type-check with
	// no hidden propagation variables.
	if _, info, err := checkBlankSrc(t, goreBlankOrdinarySrc, false); err != nil {
		t.Fatalf("ordinary Check: %v", err)
	} else if e, z := countBlankHidden(info); e != 0 || z != 0 {
		t.Errorf("Gore=false: got %d hidden error and %d hidden zero variables, want 0, 0", e, z)
	}

	// GORE enabled: trailing blank assignment targets propagate errors.
	if _, info, err := checkBlankSrc(t, goreBlankSrc, true); err != nil {
		t.Fatalf("Gore=true Check: %v", err)
	} else if e, z := countBlankHidden(info); e != 9 || z != 2 {
		t.Errorf("Gore=true: got %d hidden error and %d hidden zero variables, want 9, 2", e, z)
	}
	if _, info, err := checkBlankSrc(t, goreBlankOrdinarySrc, true); err != nil {
		t.Fatalf("Gore=true ordinary Check: %v", err)
	} else if e, z := countBlankHidden(info); e != 4 || z != 0 {
		t.Errorf("Gore=true ordinary: got %d hidden error and %d hidden zero variables, want 4, 0", e, z)
	}

	// GORE-only superset: _ = multi-result call and _ := error-only call.
	if _, _, err := checkBlankSrc(t, goreBlankOnlySrc, true); err != nil {
		t.Fatalf("Gore=true GORE-only Check: %v", err)
	}
	if _, _, err := checkBlankSrc(t, goreBlankOnlySrc, false); err == nil {
		t.Error("Gore=false GORE-only source unexpectedly type-checked")
	}

	// Invalid propagation is rejected only when GORE is enabled.
	if _, _, err := checkBlankSrc(t, goreBlankBadSrc, true); err == nil {
		t.Error("Gore=true invalid source unexpectedly type-checked")
	} else if !strings.Contains(err.Error(), "propagation statement not allowed here") {
		t.Errorf("Gore=true invalid source: got %v", err)
	}
	if _, _, err := checkBlankSrc(t, goreBlankBadSrc, false); err != nil {
		t.Fatalf("Gore=false invalid-for-GORE source: %v", err)
	}
}

func BenchmarkGoreCheck(b *testing.B) {
	f := parseGoreBench(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		info := &Info{
			Defs: make(map[*syntax.Name]Object),
			Uses: make(map[*syntax.Name]Object),
		}
		conf := Config{}
		if _, err := conf.Check("p", []*syntax.File{f}, info); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGoreBlankCheck(b *testing.B) {
	f := parseBlankSrc(b, goreBlankSrc)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		info := &Info{
			Defs: make(map[*syntax.Name]Object),
			Uses: make(map[*syntax.Name]Object),
		}
		conf := Config{Gore: true}
		if _, err := conf.Check("p", []*syntax.File{f}, info); err != nil {
			b.Fatal(err)
		}
	}
}
