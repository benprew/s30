package main

import (
	"os"
	"strings"
	"testing"
)

func TestWebPagesCenterAndScaleGame(t *testing.T) {
	tests := []struct {
		path     string
		required []string
		forbid   []string
	}{
		{
			path: "index.html",
			required: []string{
				"background: #111;",
				"display: grid;",
				"place-items: center;",
				"width: var(--avail-w);",
				"height: var(--avail-h);",
			},
			forbid: []string{`width="1024"`, `height="768"`, "4 / 3"},
		},
		{
			path: "main.html",
			required: []string{
				"place-items: center;",
				"canvas",
				"width: 100vw !important;",
				"height: 100vh !important;",
				"width: 100dvw !important;",
				"height: 100dvh !important;",
			},
			forbid: []string{"4 / 3"},
		},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			contents, err := os.ReadFile(test.path)
			if err != nil {
				t.Fatal(err)
			}

			page := string(contents)
			for _, required := range test.required {
				if !strings.Contains(page, required) {
					t.Errorf("missing responsive web style %q", required)
				}
			}
			for _, forbidden := range test.forbid {
				if strings.Contains(page, forbidden) {
					t.Errorf("fixed game dimension remains: %q", forbidden)
				}
			}
		})
	}
}
