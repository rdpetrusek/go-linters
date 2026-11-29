package plugin

import (
	"github.com/golangci/plugin-module-register/register"
	"github.com/rdpetrusek/go-linters/analyzers/nocomment"
	"github.com/rdpetrusek/go-linters/analyzers/noreadme"
	"golang.org/x/tools/go/analysis"
)

func init() { register.Plugin("nodocs", NewNoDocs) }

// NoDocsPlugin provides the analyzers that forbid comments and README files.
type NoDocsPlugin struct{}

// NewNoDocs constructs the plugin that forbids comments and README files.
func NewNoDocs(_ any) (register.LinterPlugin, error) { return &NoDocsPlugin{}, nil }

// GetLoadMode requests syntax only, which the analyzers need.
func (*NoDocsPlugin) GetLoadMode() string { return register.LoadModeSyntax }

// BuildAnalyzers returns the comment and README analyzers.
func (*NoDocsPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{nocomment.Analyzer, noreadme.Analyzer}, nil
}
