package unit

import (
	"testing"

	"mcp-server/internal/config"

	"gopkg.in/yaml.v3"
)

const annotationsYAML = `
static_readonly_tool: &static_readonly_tool
  destructive_hint: true
  idempotent_hint: true
  readonly_hint: true
  open_world: true

val:
  <<: *static_readonly_tool
  var1: value1
  var2: value2
`

type (
	annotationsFixture struct {
		Val annotatedTool `yaml:"val"`
	}
	annotatedTool struct {
		config.ToolAnnotations `yaml:",inline"`
		Var1                   string `yaml:"var1"`
		Var2                   string `yaml:"var2"`
	}
)

// tools.yaml shares annotations between tools through a merge anchor, so an
// inlined ToolAnnotations has to absorb them without losing the tool's own keys.
func TestToolAnnotationsMergeFromAnchor(t *testing.T) {
	var fixture annotationsFixture
	if err := yaml.Unmarshal([]byte(annotationsYAML), &fixture); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	cfg := fixture.Val

	if !cfg.DestructiveHint || !cfg.IdempotentHint || !cfg.ReadOnlyHint || !cfg.OpenWorld {
		t.Errorf("annotations not merged from the anchor: %+v", cfg.ToolAnnotations)
	}
	if cfg.Var1 != "value1" || cfg.Var2 != "value2" {
		t.Errorf("own fields lost during merge: %q, %q", cfg.Var1, cfg.Var2)
	}
}

// Tool names come from the YAML map keys, not from a field.
func TestToolNamesDerivedFromYAMLKeys(t *testing.T) {
	cfg, err := config.LoadMCPConfig()
	if err != nil {
		t.Fatalf("load tools.yaml: %v", err)
	}

	if cfg.GetChains.Name != "get_chains" {
		t.Errorf("name = %q, want %q", cfg.GetChains.Name, "get_chains")
	}
	if cfg.RequestIntegration.Name != "request_integration" {
		t.Errorf("name = %q, want %q", cfg.RequestIntegration.Name, "request_integration")
	}
}
