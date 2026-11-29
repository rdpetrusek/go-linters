package noreadme_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rdpetrusek/go-linters/analyzers/noreadme"
	"golang.org/x/tools/go/analysis"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  []string
	}{
		{"upper case markdown", []string{"README.md"}, []string{"README.md"}},
		{"no extension", []string{"README"}, []string{"README"}},
		{"lower case text", []string{"readme.txt"}, []string{"readme.txt"}},
		{"mixed case rst", []string{"ReadMe.rst"}, []string{"ReadMe.rst"}},
		{"nested folder", []string{"ui/web/README.md"}, []string{"ui/web/README.md"}},
		{"several", []string{"README.md", "docs/readme.md"}, []string{"README.md", "docs/readme.md"}},
		{"similar names are not readmes", []string{"readme_helper.go", "notreadme.md", "READMES.md", "docs/guide.md"}, nil},
		{"node modules and vendor are skipped", []string{"ui/node_modules/pkg/README.md", "vendor/x/README.md"}, nil},
		{"git internals are skipped", []string{".git/README"}, nil},
		{"no files", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "go.mod"), "module example.com/x\n")
			write(t, filepath.Join(root, "x.go"), "package x\n")
			for _, name := range tc.files {
				write(t, filepath.Join(root, filepath.FromSlash(name)), "docs\n")
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filepath.Join(root, "x.go"), "package x\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			pass := &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Report: func(d analysis.Diagnostic) {
				if !strings.Contains(d.Message, "not allowed") {
					t.Errorf("message %q does not say why", d.Message)
				}
				_, list, _ := strings.Cut(d.Message, "Delete: ")
				if filename := fset.Position(d.Pos).Filename; !strings.HasSuffix(filename, ".go") {
					t.Errorf("position %q is not a Go file, which golangci-lint would drop", filename)
				}
				got = strings.Split(list, ", ")
			}}
			if _, err = noreadme.Analyzer.Run(pass); err != nil {
				t.Fatal(err)
			}
			second, err := parser.ParseFile(fset, filepath.Join(root, "other", "y.go"), "package y\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			again := 0
			otherPass := &analysis.Pass{Fset: fset, Files: []*ast.File{second}, Report: func(analysis.Diagnostic) { again++ }}
			if _, err = noreadme.Analyzer.Run(otherPass); err != nil {
				t.Fatal(err)
			}
			if again != 0 {
				t.Fatalf("a second package of the same repository reported %d findings, want 0", again)
			}
			sort.Strings(got)
			sort.Strings(tc.want)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
