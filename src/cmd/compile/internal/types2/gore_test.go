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
