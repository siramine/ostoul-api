package integrations

import "testing"

func TestBuildApiKeyTemplates(t *testing.T) {
	templates := BuildApiKeyTemplates()
	if len(templates) != len(apiKeyTemplateDefs) {
		t.Fatalf("expected %d templates, got %d", len(apiKeyTemplateDefs), len(templates))
	}
	if templates[0].ID != "read_only" || templates[0].Scopes != "read" {
		t.Fatalf("first template=%+v", templates[0])
	}
}

func TestBuildPartnerGuide(t *testing.T) {
	guide := BuildPartnerGuide()
	if guide.Version != "1" {
		t.Fatalf("version=%q", guide.Version)
	}
	if len(guide.Sections) < 4 {
		t.Fatalf("expected >=4 sections, got %d", len(guide.Sections))
	}
}
