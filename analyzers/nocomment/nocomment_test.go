package nocomment_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/rdpetrusek/go-linters/analyzers/nocomment"
	"golang.org/x/tools/go/analysis"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name, filename, source string
		wantLines              []int
	}{
		{"line comment", "sample.go", "package sample\n\n// explains\nfunc F() {}\n", []int{3}},
		{"block comment", "sample.go", "package sample\n\n/* explains */\nfunc F() {}\n", []int{3}},
		{"trailing comment", "sample.go", "package sample\n\nvar X = 1 // why\n", []int{3}},
		{"package doc", "sample.go", "// Package sample does things.\npackage sample\n", []int{1}},
		{"multi line doc is one finding", "sample.go", "package sample\n\n// a\n// b\n// c\nfunc F() {}\n", []int{3}},
		{"separate groups are separate findings", "sample.go", "package sample\n\n// a\n\n// b\nfunc F() {}\n", []int{3, 5}},
		{"text next to a directive still fails", "sample.go", "package sample\n\n// explains\n//go:noinline\nfunc F() {}\n", []int{3}},
		{"approved marker with link", "sample.go", "package sample\n\n// skip-lint: https://github.com/rdpetrusek/onboarding/issues/44#issuecomment-7263708258\n// The vendor requires this value.\nvar X = 1\n", nil},
		{"approved trailing marker", "sample.go", "package sample\n\nvar X = 1 // skip-lint: https://github.com/rdpetrusek/onboarding/issues/44#issuecomment-7263708258 vendor value\n", nil},
		{"approved block marker", "sample.go", "package sample\n\n/* skip-lint: https://github.com/rdpetrusek/onboarding/issues/44#issuecomment-7263708258 why */\nvar X = 1\n", nil},
		{"approved multiline block marker", "sample.go", "package sample\n\n/*\n * skip-lint: https://github.com/rdpetrusek/onboarding/issues/44#issuecomment-7263708258\n * why\n */\nvar X = 1\n", nil},
		{"approved review comment link", "sample.go", "package sample\n\n// skip-lint: https://github.com/a/b/pull/3#discussion_r12\nvar X = 1\n", nil},
		{"same text without marker fails", "sample.go", "package sample\n\n// The vendor requires this value.\nvar X = 1\n", []int{3}},
		{"marker without link fails", "sample.go", "package sample\n\n// skip-lint:\n// The vendor requires this value.\nvar X = 1\n", []int{3}},
		{"marker with a non approval link fails", "sample.go", "package sample\n\n// skip-lint: https://example.com/ok\nvar X = 1\n", []int{3}},
		{"marker with a link to an issue not a comment fails", "sample.go", "package sample\n\n// skip-lint: https://github.com/a/b/issues/3\nvar X = 1\n", []int{3}},
		{"marker in another group does not approve this one", "sample.go", "package sample\n\n// skip-lint: https://github.com/rdpetrusek/onboarding/issues/44#issuecomment-7263708258\n\n// other text\nvar X = 1\n", []int{5}},
		{"marker only applies to its comment run", "sample.go", "package sample\n\n// skip-lint: not-a-link\n// first\n//go:noinline\n// second\nvar X = 1\n", []int{3, 6}},
		{"no comments", "sample.go", "package sample\n\nfunc F() {}\n", nil},
		{"build constraint", "sample.go", "//go:build linux\n\npackage sample\n", nil},
		{"legacy build constraint", "sample.go", "// +build linux\n\npackage sample\n", nil},
		{"compact legacy build constraint", "sample.go", "//+build linux\n\npackage sample\n", nil},
		{"tabbed legacy build constraint", "sample.go", "//\t+build linux\n\npackage sample\n", nil},
		{"generate directive", "sample.go", "package sample\n\n//go:generate stringer -type=T\ntype T int\n", nil},
		{"compiler directive", "sample.go", "package sample\n\n//go:noinline\nfunc F() {}\n", nil},
		{"embed directive", "sample.go", "package sample\n\nimport _ \"embed\"\n\n//go:embed x.txt\nvar X string\n", nil},
		{"line directive", "sample.go", "package sample\n\n//line other.go:10\nfunc F() {}\n", nil},
		{"cgo export", "sample.go", "package sample\n\n//export F\nfunc F() {}\n", nil},
		{"nolint", "sample.go", "package sample\n\nvar X = 1 //nolint:unused\n", nil},
		{"nolint explanation can mention this analyzer", "sample.go", "package sample\n\nvar X = 1 //nolint:unused // retained for nodocs integration\n", nil},
		{"bare nolint", "sample.go", "package sample\n\nvar X = 1 //nolint\n", nil},
		{"nolint nodocs is not a directive", "sample.go", "package sample\n\nvar X = 1 //nolint:nodocs\n", []int{3}},
		{"nolint nocomment is not a directive", "sample.go", "package sample\n\nvar X = 1 //nolint:nocomment\n", []int{3}},
		{"nolint prose is not a directive", "sample.go", "package sample\n\nvar X = 1 //nolint arbitrary prose\n", []int{3}},
		{"spaced nolint is not a directive", "sample.go", "package sample\n\nvar X = 1 // nolint:unused\n", []int{3}},
		{"lint ignore", "sample.go", "package sample\n\n//lint:ignore U1000 kept\nvar X = 1\n", nil},
		{"revive directive", "sample.go", "package sample\n\n//revive:disable:exported\nvar X = 1\n", nil},
		{"gosec nosec", "sample.go", "package sample\n\nvar X = 1 // #nosec G101\n", nil},
		{"block gosec nosec", "sample.go", "package sample\n\n/* #nosec G101 */\nvar X = 1\n", nil},
		{"multiline block gosec nosec", "sample.go", "package sample\n\n/*\n * #nosec G101\n */\nvar X = 1\n", nil},
		{"go directive with a space is not a directive", "sample.go", "package sample\n\n//go: prose\nvar X = 1\n", []int{3}},
		{"cgo preamble", "sample.go", "package sample\n\n/*\n#include <stdio.h>\n*/\nimport \"C\"\n", nil},
		{"comment before an ordinary import", "sample.go", "package sample\n\n// why\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n", []int{3}},
		{"generated file", "sample.go", "// Code generated by tool. DO NOT EDIT.\n\npackage sample\n\n// explains\nfunc F() {}\n", nil},
		{"generated marker after the package clause does not exempt", "sample.go", "package sample\n\n// Code generated by tool. DO NOT EDIT.\nfunc F() {}\n", []int{3}},
		{"example output", "sample_test.go", "package sample\n\nfunc ExampleF() {\n\t// Output:\n\t// hi\n}\n", nil},
		{"example output with line directive", "sample_test.go", "//line /virtual/sample.go:1\npackage sample\n\nfunc ExampleF() {\n\t// Output:\n\t// hi\n}\n", nil},
		{"named example output", "sample_test.go", "package sample\n\nfunc Example_suffix() {\n\t// Output:\n\t// hi\n}\n", nil},
		{"example unordered output", "sample_test.go", "package sample\n\nfunc ExampleF() {\n\t// Unordered output:\n\t// hi\n}\n", nil},
		{"example with prose still fails", "sample_test.go", "package sample\n\nfunc ExampleF() {\n\t// prints hi\n\t// Output:\n\t// hi\n}\n", []int{4}},
		{"output comment outside an example fails", "sample_test.go", "package sample\n\nfunc helper() {\n\t// Output:\n\t// hi\n}\n", []int{4}},
		{"output comment outside a test file fails", "sample.go", "package sample\n\nfunc ExampleF() {\n\t// Output:\n\t// hi\n}\n", []int{4}},
		{"example with parameters does not exempt output", "sample_test.go", "package sample\n\nfunc ExampleF(value string) {\n\t// Output:\n\t// hi\n}\n", []int{4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.filename, tc.source, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			var gotLines []int
			var messages []string
			pass := &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Report: func(d analysis.Diagnostic) {
				gotLines = append(gotLines, fset.Position(d.Pos).Line)
				messages = append(messages, d.Message)
				if !strings.Contains(d.Message, "not allowed") || !strings.Contains(d.Message, "line") || !strings.Contains(d.Message, "needs the user's explicit approval") {
					t.Errorf("message %q does not say where and why", d.Message)
				}
			}}
			if _, err = nocomment.Analyzer.Run(pass); err != nil {
				t.Fatal(err)
			}
			if len(gotLines) != len(tc.wantLines) {
				t.Fatalf("got findings on lines %v, want %v", gotLines, tc.wantLines)
			}
			for i := range gotLines {
				if gotLines[i] != tc.wantLines[i] {
					t.Fatalf("got findings on lines %v, want %v", gotLines, tc.wantLines)
				}
			}
			if tc.name == "marker only applies to its comment run" {
				if !strings.Contains(messages[0], "has the skip-lint marker") {
					t.Errorf("first message %q does not identify the invalid marker", messages[0])
				}
				if strings.Contains(messages[1], "has the skip-lint marker") {
					t.Errorf("second message %q incorrectly inherited the marker", messages[1])
				}
			}
		})
	}
}
