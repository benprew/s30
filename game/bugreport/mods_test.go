package bugreport

import (
	"strings"
	"testing"

	"github.com/benprew/s30/game/save"
)

func TestBugReportMarkdownIncludesActiveMods(t *testing.T) {
	r := &BugReport{
		ActiveScreen: "World",
		Environment: EnvironmentInfo{
			OS:          "darwin",
			Arch:        "arm64",
			GameVersion: "0.9.0",
			ActiveMods: []save.ModRef{
				{ID: "pauper-93-94", Name: "Pauper 93/94", Version: "1.0.0"},
			},
		},
	}

	md := r.ToMarkdown()
	if !strings.Contains(md, "Pauper 93/94") || !strings.Contains(md, "pauper-93-94") {
		t.Fatalf("expected markdown to include active mod info, got:\n%s", md)
	}
}
