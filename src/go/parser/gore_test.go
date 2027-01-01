// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser

import (
	"go/ast"
	"go/token"
	"internal/gore"
	"testing"
)

const goreParseSrc = `package p

func f() error {
	a, ? := g()
	b, c, ? := h()
	a, ? = g()
	? := g()
	_, ? = g()
	return nil
}
`

func TestParsePropagate(t *testing.T) {
	fset := token.NewFileSet()
	file, err := ParseFile(fset, "gore.go", goreParseSrc, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}

	var stmts []*ast.PropagateStmt
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.PropagateStmt); ok {
			stmts = append(stmts, s)
		}
		return true
	})

	want := []struct {
		lhs  int
		rhs  int
		tok  token.Token
		text string
	}{
		{1, 1, token.DEFINE, "a"},
		{2, 1, token.DEFINE, "b"},
		{1, 1, token.ASSIGN, "a"},
		{0, 1, token.DEFINE, ""},
		{1, 1, token.ASSIGN, "_"},
	}
	if len(stmts) != len(want) {
		t.Fatalf("found %d propagation statements, want %d", len(stmts), len(want))
	}
	for i, s := range stmts {
		w := want[i]
		if len(s.Lhs) != w.lhs || len(s.Rhs) != w.rhs || s.Tok != w.tok {
			t.Errorf("stmt %d: got %d lhs, %d rhs, %v; want %d, %d, %v",
				i, len(s.Lhs), len(s.Rhs), s.Tok, w.lhs, w.rhs, w.tok)
		}
		if w.lhs > 0 {
			if s.Pos() != s.Lhs[0].Pos() {
				t.Errorf("stmt %d: Pos() = %v, want first Lhs pos %v", i, s.Pos(), s.Lhs[0].Pos())
			}
			if id, ok := s.Lhs[0].(*ast.Ident); !ok || id.Name != w.text {
				t.Errorf("stmt %d: first Lhs = %v, want ident %q", i, s.Lhs[0], w.text)
			}
		} else {
			if s.Pos() != s.MarkerPos {
				t.Errorf("stmt %d: Pos() = %v, want MarkerPos %v", i, s.Pos(), s.MarkerPos)
			}
		}
		if got := fset.Position(s.MarkerPos).Column; got == 0 {
			t.Errorf("stmt %d: invalid MarkerPos %v", i, s.MarkerPos)
		}
		if s.MarkerPos >= s.TokPos {
			t.Errorf("stmt %d: MarkerPos %v not before TokPos %v", i, s.MarkerPos, s.TokPos)
		}
		if s.End() != s.Rhs[len(s.Rhs)-1].End() {
			t.Errorf("stmt %d: End() = %v, want Rhs end %v", i, s.End(), s.Rhs[len(s.Rhs)-1].End())
		}
	}

	// The token spelling is driven by the central configuration.
	if got := token.PROPAGATE.String(); got != gore.TokenString {
		t.Errorf("token.PROPAGATE.String() = %q, want %q", got, gore.TokenString)
	}
}

func BenchmarkParseGore(b *testing.B) {
	b.SetBytes(int64(len(goreParseSrc)))
	for b.Loop() {
		if _, err := ParseFile(token.NewFileSet(), "", goreParseSrc, ParseComments); err != nil {
			b.Fatal(err)
		}
	}
}
