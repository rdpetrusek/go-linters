// Package noreadme reports README files anywhere in the repository being checked.
package noreadme

import (
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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

// golangci-lint uses one token.FileSet for all packages loaded in a single
// analysis run. Keep the claim scoped to that FileSet so a later run of the
// analyzer can inspect the same repository again without retaining every old
// FileSet forever.
var claims = struct {
	sync.Mutex
	fsets map[string]*token.FileSet
}{fsets: make(map[string]*token.FileSet)}

func isReadme(name string) bool {
	lower := strings.ToLower(name)
	return lower == "readme" || strings.HasPrefix(lower, "readme.")
}

func repositoryRoot(filename string) string {
	absolute, err := filepath.Abs(filename)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(filepath.Clean(absolute))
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

func claim(root string, fset *token.FileSet) bool {
	claims.Lock()
	defer claims.Unlock()
	if claims.fsets[root] == fset {
		return false
	}
	claims.fsets[root] = fset
	return true
}

func hasGitMetadata(path string) bool {
	_, err := os.Lstat(filepath.Join(path, ".git"))
	return err == nil
}

func isSkippedPath(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return false
	}
	for _, part := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		if skippedDirs[part] {
			return true
		}
	}
	return false
}

func nestedWorktree(root, rel string) bool {
	dir := filepath.Dir(rel)
	for dir != "." && dir != "" {
		if hasGitMetadata(filepath.Join(root, dir)) {
			return true
		}
		dir = filepath.Dir(dir)
	}
	return false
}

// gitReadmes lets Git apply the repository's ignore rules, which avoids
// walking caches and other ignored trees. It also naturally excludes files in
// nested worktrees; nestedWorktree handles a worktree path that the outer Git
// repository happens to report as untracked.
func gitReadmes(root string) ([]string, bool) {
	cmd := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	var found []string
	for _, name := range strings.Split(string(out), "\x00") {
		if name == "" {
			continue
		}
		rel := filepath.FromSlash(name)
		if isSkippedPath(root, filepath.Join(root, rel)) || nestedWorktree(root, rel) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, rel)); err != nil {
			continue
		}
		if isReadme(filepath.Base(rel)) {
			found = append(found, filepath.ToSlash(rel))
		}
	}
	sort.Strings(found)
	return found, true
}

func walkReadmes(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (skippedDirs[entry.Name()] || hasGitMetadata(path)) {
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
	sort.Strings(found)
	return found, nil
}

func run(pass *analysis.Pass) (any, error) {
	if len(pass.Files) == 0 || pass.Fset == nil {
		return nil, nil
	}
	var anchor *ast.File
	for _, file := range pass.Files {
		if !ast.IsGenerated(file) {
			anchor = file
			break
		}
	}
	if anchor == nil {
		return nil, nil
	}
	position := pass.Fset.PositionFor(anchor.Package, false)
	if position.Filename == "" {
		return nil, nil
	}
	root := repositoryRoot(position.Filename)
	if root == "" || !claim(root, pass.Fset) {
		return nil, nil
	}

	found, ok := gitReadmes(root)
	if !ok {
		var err error
		found, err = walkReadmes(root)
		if err != nil {
			return nil, err
		}
	}
	if len(found) > 0 {
		pass.Reportf(anchor.Package, "README files are not allowed: documentation goes stale and misleads, so the code and its commands must describe themselves. Delete: %s", strings.Join(found, ", "))
	}
	return nil, nil
}
