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
