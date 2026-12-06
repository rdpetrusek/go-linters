# go-linters

Reusable Go `go/analysis` analyzers and a module plugin for
[golangci-lint](https://golangci-lint.run/). The current example analyzer,
`todoowner`, reports `// TODO:` and `// TODO():` comments without an owner.
`multiimpl` reports named interfaces with fewer than two concrete implementations
in non-test packages of the same Go module. A named type and its pointer count as
one implementation. It scans the module using the default Go build environment;
test-only types, external modules, aliases, generic types and generic interfaces
are excluded. Constraint interfaces with type sets are skipped. Implementations
in other modules cannot be discovered. If any module package fails to load,
analysis fails rather than reporting incomplete counts.

## Use with golangci-lint

Install golangci-lint v2.7.2 (requires Go 1.24 or newer):

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.7.2
```

Ensure Go's binary directory (`GOBIN`, or `GOPATH/bin` when `GOBIN` is
unset) is on your `PATH`. Git and network access are needed to build the custom
binary.

In the consuming repository, create `.custom-gcl.yml`:

```yaml
version: v2.7.2
plugins:
  - module: github.com/rdpetrusek/go-linters
    import: github.com/rdpetrusek/go-linters/plugin
    version: vX.Y.Z
```

Replace `vX.Y.Z` with a published version of this module. A release containing
the plugin must be published before a release tag can be used. Build the
custom binary once from the consuming repository:

```sh
golangci-lint custom
```

This produces `./custom-gcl`. Enable the `shared` plugin in the consuming
repository's `.golangci.yml` alongside any standard linters it uses:

```yaml
version: "2"
linters:
  enable:
    - govet
    - shared
  settings:
    custom:
      shared:
        type: module
```

Merge these entries into an existing configuration rather than duplicating its
`linters` section. Then run:

```sh
./custom-gcl run ./...
```

The custom binary supports the normal golangci-lint CLI and config discovery;
use `--config` to select a file explicitly. Build again when the pinned
plugin version changes. Use the same pinned configuration and commands locally
and in CI. The `shared` plugin currently enables its registered analyzers as
a group; individual analyzers cannot be selected separately through it.

## Forbid comments and README files

The separate `nodocs` plugin (not part of `shared`, so enabling `shared` never
turns it on) fails any comment in checked Go code and any README file in the
repository, with a plain-words message. Enable it next to `shared`:

```yaml
linters:
  enable:
    - nodocs
  settings:
    custom:
      nodocs:
        type: module
```

It contains two analyzers, `nocomment` and `noreadme`, importable directly like
the others.

`nocomment` reports each line comment, block comment and doc comment, once per
unbroken run of comment lines, with its line numbers. Only text that tools read
is exempt:

- `//go:` directives (`go:build`, `go:generate`, `go:embed`, `go:noinline`, `go:linkname` and the rest); `//go: prose` is not a directive
- legacy `// +build` constraints, including the tabbed form used by older generators
- `//line` and `/*line` directives, and cgo `//export`
- lint suppressions and directives: `//nolint` and `//nolint:<other-linter>` (no space after `//`), `//lint:`, `//revive:`, and line or block `#nosec`; `//nolint:nodocs`, `//nolint:nocomment`, and `//nolint` followed by prose are not exemptions because they would bypass this rule
- the cgo preamble comment directly before `import "C"`
- `// Output:` and `// Unordered output:` comments inside `Example` functions in `_test.go` files
- every comment in a generated file (`// Code generated ... DO NOT EDIT.` before the package clause)

Approved comments: a human-written comment is allowed only when it carries the
marker `skip-lint:` followed by a link to the comment in which the user
approved it, for example:

```go
// skip-lint: https://github.com/OWNER/REPO/issues/44#issuecomment-7263708258
// The vendor requires this exact value; no name or test can say so.
```

The link must be a GitHub issue or pull request comment (`#issuecomment-N`,
`#pullrequestreview-N` or `#discussion_rN`). The marker may sit on any line of
the comment group, or on a trailing or block comment. The analyzer checks the
form of the link only, offline; the approval itself is verified by opening the
link. A comment with no marker, or a marker with no link, fails and the message
says the comment needs the user's explicit approval.

`noreadme` reports every file named `README` or `README.<anything>`, in any case
and any folder of the repository (the directory holding `.git`, else the Go
module root). In a Git repository it uses Git's tracked/untracked file list, so
Git-ignored directories and nested worktrees are excluded; the fallback walk
also excludes `.git`, `node_modules`, and `vendor`. It reports once per
analysis load, on a non-generated Go package, listing every README path,
because golangci-lint drops findings that point at non-Go files. A later
analysis load can report the same repository again. golangci-lint caches results
per Go package, so a README added without any Go change may not be seen until
`golangci-lint cache clean` or a fresh CI checkout.

## Use with other Go analysis tools

Go tools that support `golang.org/x/tools/go/analysis` can import an analyzer
directly. For example:

```go
import (
    "github.com/rdpetrusek/go-linters/analyzers/todoowner"
    "golang.org/x/tools/go/analysis/multichecker"
)

func main() {
    multichecker.Main(todoowner.Analyzer)
}
```

Add a pinned version of this module to the tool's Go dependencies.

## Develop analyzers

Add reusable analyzer packages under `analyzers/` and register them in the
plugin's `BuildAnalyzers`. Run `go test ./...`; CI also exercises the
module-plugin build and a direct import from a separate Go module.
