// Package noreadme reports README files anywhere in the repository being checked.
package noreadme

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports every file named README, in any case, with or without an extension.
var Analyzer = &analysis.Analyzer{
	Name: "noreadme",
	Doc:  "report README files anywhere in the repository",
	Run:  run,
}

var skippedDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true}

var claimed sync.Map

func isReadme(name string) bool {
	lower := strings.ToLower(name)
	return lower == "readme" || strings.HasPrefix(lower, "readme.")
}

func repositoryRoot(filename string) string {
	dir := filepath.Dir(filename)
	module := ""
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if module == "" {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				module = dir
			}
		}
		parent := filepath.Dir(dir)
		if dir == parent {
			return module
		}
		dir = parent
	}
}

func run(pass *analysis.Pass) (any, error) {
	if len(pass.Files) == 0 {
		return nil, nil
	}
	anchor := pass.Fset.File(pass.Files[0].Pos())
	root := repositoryRoot(anchor.Name())
	if root == "" {
		return nil, nil
	}
	if _, done := claimed.LoadOrStore(root, true); done {
		return nil, nil
	}
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skippedDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if isReadme(entry.Name()) {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				rel = path
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(found) > 0 {
		pass.Reportf(pass.Files[0].Package, "README files are not allowed: documentation goes stale and misleads, so the code and its commands must describe themselves. Delete: %s", strings.Join(found, ", "))
	}
	return nil, nil
}
