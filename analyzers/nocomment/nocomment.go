// Package nocomment reports every comment that is not read by a tool.
package nocomment

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports line and block comments in checked Go code, except tool
// directives and generated files.
var Analyzer = &analysis.Analyzer{
	Name: "nocomment",
	Doc:  "report comments; only text that tools read (directives, cgo preambles, example output) and generated files are allowed",
	Run:  run,
}

var directivePrefixes = []string{
	"go:",
	"line ",
	"export ",
	" +build ",
	"nolint",
	"lint:",
	"revive:",
	"#nosec",
	" #nosec",
}

func isDirective(text string) bool {
	if strings.HasPrefix(text, "/*") {
		return strings.HasPrefix(text, "/*line ")
	}
	body := strings.TrimPrefix(text, "//")
	for _, prefix := range directivePrefixes {
		if strings.HasPrefix(body, prefix) {
			return true
		}
	}
	return false
}

func commentBody(text string) string {
	text = strings.TrimPrefix(text, "//")
	text = strings.TrimPrefix(text, "/*")
	return strings.ToLower(strings.TrimSpace(text))
}

func isExampleOutput(group *ast.CommentGroup) bool {
	body := commentBody(group.List[0].Text)
	return strings.HasPrefix(body, "output:") || strings.HasPrefix(body, "unordered output:")
}

func exemptGroups(pass *analysis.Pass, file *ast.File) map[*ast.CommentGroup]bool {
	exempt := map[*ast.CommentGroup]bool{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				if imp, ok := spec.(*ast.ImportSpec); ok && imp.Path.Value == `"C"` {
					exempt[d.Doc] = true
					exempt[imp.Doc] = true
				}
			}
		case *ast.FuncDecl:
			if d.Body == nil || !strings.HasPrefix(d.Name.Name, "Example") || !strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
				continue
			}
			for _, group := range file.Comments {
				if group.Pos() > d.Body.Lbrace && group.End() < d.Body.Rbrace && isExampleOutput(group) {
					exempt[group] = true
				}
			}
		}
	}
	return exempt
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		exempt := exemptGroups(pass, file)
		for _, group := range file.Comments {
			if exempt[group] {
				continue
			}
			reportRuns(pass, group)
		}
	}
	return nil, nil
}

func reportRuns(pass *analysis.Pass, group *ast.CommentGroup) {
	var start, last *ast.Comment
	flush := func() {
		if start == nil {
			return
		}
		first := pass.Fset.Position(start.Pos()).Line
		end := pass.Fset.Position(last.End()).Line
		lines := fmt.Sprintf("line %d", first)
		if end > first {
			lines = fmt.Sprintf("lines %d-%d", first, end)
		}
		pass.Reportf(start.Pos(), "comment at %s is not allowed: code must describe itself, so delete the comment or rename the code until it needs none; only tool directives such as //go:build or //nolint are allowed", lines)
		start, last = nil, nil
	}
	for _, comment := range group.List {
		if isDirective(comment.Text) {
			flush()
			continue
		}
		if start == nil {
			start = comment
		}
		last = comment
	}
	flush()
}
