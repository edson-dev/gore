// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"testing"

	"cmd/go/internal/load"
)

func TestGoreEnabled(t *testing.T) {
	tests := []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-N"}, false},
		{[]string{"-gore"}, true},
		{[]string{"--gore"}, true},
		{[]string{"-gore=true"}, true},
		{[]string{"-gore=false"}, false},
		{[]string{"-gore", "-gore=false"}, false},
		{[]string{"-gore=false", "-gore"}, true},
	}
	for _, tt := range tests {
		if got := goreEnabled(tt.flags); got != tt.want {
			t.Errorf("goreEnabled(%q) = %v, want %v", tt.flags, got, tt.want)
		}
	}
}

func TestIsStdPkg(t *testing.T) {
	tests := []struct {
		name string
		pkg  load.Package
		want bool
	}{
		{"standard", load.Package{PackagePublic: load.PackagePublic{Standard: true, Goroot: true}}, true},
		{"standard external test", load.Package{PackagePublic: load.PackagePublic{Goroot: true, ForTest: "fmt"}}, true},
		{"goroot non-standard", load.Package{PackagePublic: load.PackagePublic{Goroot: true}}, false},
		{"external module", load.Package{PackagePublic: load.PackagePublic{ForTest: "example.com/m"}}, false},
	}
	for _, tt := range tests {
		if got := isStdPkg(&tt.pkg); got != tt.want {
			t.Errorf("%s: isStdPkg = %v, want %v", tt.name, got, tt.want)
		}
	}
}
