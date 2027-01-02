// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"internal/gore"
	"strings"
	"testing"

	. "go/types"
)

const goreSrc = `package p

type errT struct{}

func (errT) Error() string { return "e" }

func one() (int, error)              { return 1, nil }
func two() (string, int, error)      { return "s", 2, nil }
func onlyErr() error                 { return nil }
func strict() (int, errT)            { return 1, errT{} }
func many() (int, int, error)        { return 1, 2, nil }
func strErr() (string, error)        { return "s", nil }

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

func parseGoreSrc(t testing.TB) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "gore.go", goreSrc, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	return fset, file
}

func TestGoreTypeCheck(t *testing.T) {
	fset, file := parseGoreSrc(t)
	var conf Config
	info := &Info{
		Defs:   make(map[*ast.Ident]Object),
		Uses:   make(map[*ast.Ident]Object),
		Scopes: make(map[ast.Node]*Scope),
	}
	pkg, err := conf.Check("p", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(pkg.Scope().Names()) == 0 {
		t.Fatal("empty package scope")
	}

	// Every propagation introduces a fresh hidden variable whose name
	// contains the (unspellable) propagation token.
	var errVars, zeroVars int
	visited := make(map[*Scope]bool)
	for _, scope := range info.Scopes {
		if visited[scope] {
			continue
		}
		visited[scope] = true
		seen := make(map[string]bool)
		for _, name := range scope.Names() {
			if !strings.Contains(name, gore.TokenString) {
				continue
			}
			if seen[name] {
				t.Errorf("hidden variable %q declared twice in one scope", name)
			}
			seen[name] = true
			switch {
			case strings.HasPrefix(name, gore.TokenString+"err"):
				errVars++
			case strings.HasPrefix(name, gore.TokenString+"zero"):
				zeroVars++
			default:
				t.Errorf("unexpected hidden variable name %q", name)
			}
		}
	}
	if errVars != 12 {
		t.Errorf("got %d hidden error variables, want 12", errVars)
	}
	if zeroVars != 4 {
		t.Errorf("got %d hidden zero variables, want 4", zeroVars)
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

func parseSrc(t testing.TB, src string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "gore.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	return fset, file
}

func checkSrc(t testing.TB, src string, gore bool) (*Package, *Info, error) {
	t.Helper()
	fset, file := parseSrc(t, src)
	conf := Config{Gore: gore}
	info := &Info{
		Defs:   make(map[*ast.Ident]Object),
		Uses:   make(map[*ast.Ident]Object),
		Scopes: make(map[ast.Node]*Scope),
	}
	pkg, err := conf.Check("p", fset, []*ast.File{file}, info)
	return pkg, info, err
}

func countHidden(info *Info) (errVars, zeroVars int) {
	seen := make(map[*Scope]bool)
	for _, scope := range info.Scopes {
		if scope == nil || seen[scope] {
			continue
		}
		seen[scope] = true
		for _, name := range scope.Names() {
			switch {
			case strings.HasPrefix(name, gore.TokenString+"err"):
				errVars++
			case strings.HasPrefix(name, gore.TokenString+"zero"):
				zeroVars++
			}
		}
	}
	return
}

func TestGoreBlankTypeCheck(t *testing.T) {
	// GORE disabled: ordinary Go blank assignments must type-check with
	// no hidden propagation variables.
	if _, info, err := checkSrc(t, goreBlankOrdinarySrc, false); err != nil {
		t.Fatalf("ordinary Check: %v", err)
	} else if e, z := countHidden(info); e != 0 || z != 0 {
		t.Errorf("Gore=false: got %d hidden error and %d hidden zero variables, want 0, 0", e, z)
	}

	// GORE enabled: trailing blank assignment targets propagate errors.
	if _, info, err := checkSrc(t, goreBlankSrc, true); err != nil {
		t.Fatalf("Gore=true Check: %v", err)
	} else if e, z := countHidden(info); e != 9 || z != 2 {
		t.Errorf("Gore=true: got %d hidden error and %d hidden zero variables, want 9, 2", e, z)
	}
	if _, info, err := checkSrc(t, goreBlankOrdinarySrc, true); err != nil {
		t.Fatalf("Gore=true ordinary Check: %v", err)
	} else if e, z := countHidden(info); e != 4 || z != 0 {
		t.Errorf("Gore=true ordinary: got %d hidden error and %d hidden zero variables, want 4, 0", e, z)
	}

	// GORE-only superset: _ = multi-result call and _ := error-only call.
	if _, _, err := checkSrc(t, goreBlankOnlySrc, true); err != nil {
		t.Fatalf("Gore=true GORE-only Check: %v", err)
	}
	if _, _, err := checkSrc(t, goreBlankOnlySrc, false); err == nil {
		t.Error("Gore=false GORE-only source unexpectedly type-checked")
	}

	// Invalid propagation is rejected only when GORE is enabled.
	if _, _, err := checkSrc(t, goreBlankBadSrc, true); err == nil {
		t.Error("Gore=true invalid source unexpectedly type-checked")
	} else if !strings.Contains(err.Error(), "propagation statement not allowed here") {
		t.Errorf("Gore=true invalid source: got %v", err)
	}
	if _, _, err := checkSrc(t, goreBlankBadSrc, false); err != nil {
		t.Fatalf("Gore=false invalid-for-GORE source: %v", err)
	}
}

func BenchmarkGoreCheck(b *testing.B) {
	fset, file := parseGoreSrc(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		conf := Config{}
		info := &Info{
			Defs: make(map[*ast.Ident]Object),
			Uses: make(map[*ast.Ident]Object),
		}
		if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGoreBlankCheck(b *testing.B) {
	fset, file := parseSrc(b, goreBlankSrc)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		conf := Config{Gore: true}
		info := &Info{
			Defs: make(map[*ast.Ident]Object),
			Uses: make(map[*ast.Ident]Object),
		}
		if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
			b.Fatal(err)
		}
	}
}
