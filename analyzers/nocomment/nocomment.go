// Package nocomment reports every comment that is not read by a tool.
package nocomment

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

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
	"line ",
	"export ",
	"lint:",
	"revive:",
}

func hasWordBoundary(text, word string) bool {
	if !strings.HasPrefix(text, word) {
		return false
	}
	return len(text) == len(word) || text[len(word)] == ' ' || text[len(word)] == '\t'
}

func isNolintDirective(body string) bool {
	if body == "nolint" {
		return true
	}
	if !strings.HasPrefix(body, "nolint:") {
		return false
	}
	names := strings.TrimPrefix(body, "nolint:")
	if i := strings.IndexAny(names, " \t"); i >= 0 {
		names = names[:i]
	}
	for _, part := range strings.Split(names, ",") {
		if part == "nodocs" || part == "nocomment" {
			return false
		}
	}
	return true
}

func blockCommentLines(text string) []string {
	body := strings.TrimSpace(text)
	if strings.HasPrefix(body, "//") {
		body = strings.TrimPrefix(body, "//")
	} else if strings.HasPrefix(body, "/*") {
		body = strings.TrimPrefix(body, "/*")
		body = strings.TrimSuffix(body, "*/")
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "*")
		lines[i] = strings.TrimSpace(line)
	}
	return lines
}

func isDirective(text string) bool {
	if strings.HasPrefix(text, "/*") {
		if strings.HasPrefix(text, "/*line ") {
			return true
		}
		for _, line := range blockCommentLines(text) {
			if hasWordBoundary(line, "#nosec") {
				return true
			}
		}
		return false
	}
	body := strings.TrimPrefix(text, "//")
	if strings.HasPrefix(body, "go:") {
		rest := strings.TrimPrefix(body, "go:")
		return rest != "" && rest[0] != ' ' && rest[0] != '\t'
	}
	if trimmed := strings.TrimLeft(body, " \t"); hasWordBoundary(trimmed, "+build") {
		return true
	}
	if isNolintDirective(body) {
		return true
	}
	if hasWordBoundary(body, "#nosec") || hasWordBoundary(body, " #nosec") {
		return true
	}
	for _, prefix := range directivePrefixes {
		if strings.HasPrefix(body, prefix) {
			return true
		}
	}
	return false
}

const marker = "skip-lint:"

var approvalLink = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/(issues|pull)/[0-9]+#(issuecomment-[0-9]+|pullrequestreview-[0-9]+|discussion_r[0-9]+)$`)

func markerFields(text string) ([]string, bool) {
	for _, line := range blockCommentLines(text) {
		rest, found := strings.CutPrefix(line, marker)
		if found {
			return strings.Fields(rest), true
		}
	}
	return nil, false
}

func isApproved(fields []string) bool {
	return len(fields) > 0 && approvalLink.MatchString(fields[0])
}

func isExampleName(name string) bool {
	suffix := strings.TrimPrefix(name, "Example")
	if suffix == "" {
		return true
	}
	// Match go/doc's isTest rule: an Example suffix is valid when its
	// boundary is not a lower-case letter, which includes Example_suffix.
	r, _ := utf8.DecodeRuneInString(suffix)
	return !unicode.IsLower(r)
}

func isExampleFunction(d *ast.FuncDecl) bool {
	if d.Body == nil || d.Recv != nil || !strings.HasPrefix(d.Name.Name, "Example") || !isExampleName(d.Name.Name) {
		return false
	}
	if d.Type.Params != nil && len(d.Type.Params.List) != 0 {
		return false
	}
	return d.Type.Results == nil || len(d.Type.Results.List) == 0
}

func isExampleOutput(group *ast.CommentGroup) bool {
	if group == nil || len(group.List) == 0 {
		return false
	}
	for _, line := range blockCommentLines(group.List[0].Text) {
		body := strings.ToLower(line)
		if body == "" {
			continue
		}
		return strings.HasPrefix(body, "output:") || strings.HasPrefix(body, "unordered output:")
	}
	return false
}

func exemptGroups(pass *analysis.Pass, file *ast.File) map[*ast.CommentGroup]bool {
	exempt := map[*ast.CommentGroup]bool{}
	fileName := ""
	if pass.Fset != nil {
		fileName = pass.Fset.PositionFor(file.Pos(), false).Filename
	}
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
			if !isExampleFunction(d) || !strings.HasSuffix(fileName, "_test.go") {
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
	if pass.Fset == nil {
		return nil, nil
	}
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
	marked, approved := false, false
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
		if !approved {
			if marked {
				pass.Reportf(start.Pos(), "comment at %s is not allowed: it has the skip-lint marker but no link to the user's approval, and a comment needs the user's explicit approval; write the marker as // skip-lint: https://github.com/OWNER/REPO/issues/N#issuecomment-ID using the link to the comment where the user approved this exact comment", lines)
			} else {
				pass.Reportf(start.Pos(), "comment at %s is not allowed: code must describe itself, so delete the comment or rename the code until it needs none; a comment needs the user's explicit approval, recorded as // skip-lint: <link to the user's approving comment> in the same comment; only tool directives such as //go:build or //nolint are allowed otherwise", lines)
			}
		}
		start, last = nil, nil
		marked, approved = false, false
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
		if fields, found := markerFields(comment.Text); found {
			marked = true
			approved = isApproved(fields)
		}
	}
	flush()
}
