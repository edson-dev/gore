// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gore

import "testing"

func TestTokenIsValid(t *testing.T) {
	if !Valid(Token) {
		t.Fatalf("central GORE token %q (%#U) conflicts with Go syntax", Token, Token)
	}
	if string(Token) != TokenString {
		t.Fatalf("TokenString = %q, want %q", TokenString, string(Token))
	}
	if IsDedicated(Token) == IsContextual(Token) {
		t.Fatalf("token %q must be either dedicated or contextual", Token)
	}
}

func TestValidTokens(t *testing.T) {
	for _, tok := range []rune{'?', '$', '@', '#', '^'} {
		if !Valid(tok) {
			t.Errorf("Valid(%q) = false, want true", tok)
		}
	}
	for _, tok := range []rune{0, 'a', 'Z', '_', '0', ' ', '\n', '"', '\'', '(', '+', '=', '!'} {
		if Valid(tok) {
			t.Errorf("Valid(%q) = true, want false", tok)
		}
	}
}

func BenchmarkToken(b *testing.B) {
	for b.Loop() {
		if !Valid(Token) {
			b.Fatal("invalid token")
		}
		_ = TokenString
		_ = IsDedicated(Token)
		_ = IsContextual(Token)
	}
}
