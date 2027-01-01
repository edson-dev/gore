// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gore defines the central configuration for GORE
// (Go With Return Error) propagation markers.
//
// To change the GORE propagation token, edit the Token constant below
// and rebuild the toolchain. No other source file needs to be edited.
//
// The token must not conflict with ordinary Go syntax. Tokens that are
// dedicated (not otherwise part of Go's lexical grammar) are preferred:
//
//	?  $  @  #
//
// The caret '^' is also accepted as a contextual token. It stays an
// ordinary XOR operator in Go expressions and is recognized as a
// propagation marker only in the final left-hand-side marker position
// of a propagation statement such as "x, ^ := f()".
package gore

// Token is the single central definition of the GORE propagation token.
const Token = '?'

// TokenString is the textual spelling of Token.
const TokenString = string(Token)

// Valid reports whether tok can be used as the GORE propagation token
// without making ordinary Go programs ambiguous.
func Valid(tok rune) bool {
	switch tok {
	case '?', '$', '@', '#', '^':
		return true
	}
	return false
}

// IsDedicated reports whether tok is a dedicated propagation token
// (a token that is not otherwise part of Go's lexical grammar).
func IsDedicated(tok rune) bool {
	return tok == Token && tok != '^'
}

// IsContextual reports whether tok is a contextual propagation token
// (a token that is also valid ordinary Go syntax).
func IsContextual(tok rune) bool {
	return tok == Token && Token == '^'
}
