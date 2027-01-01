// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package printer

import "testing"

func TestPrintPropagate(t *testing.T) {
	const src = `package p

func f() error {
	a, ? := g()
	b, c, ? := g()
	a, ? = g()
	? := g()
	_, ? = g()
	return nil
}
`
	out, err := format([]byte(src), idempotent)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != src {
		t.Errorf("gofmt changed GORE source:\n--- got ---\n%s\n--- want ---\n%s", out, src)
	}
}
