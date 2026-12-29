package poise

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoveryCannotAuthorizeWritesForDifferentInputs(t *testing.T) {
	for _, change := range []string{"snapshot", "document", "target", "sidecar"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := Init(dir, ""); err != nil {
				t.Fatal(err)
			}
			put := func(path, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			const doc = "policy.md"
			const sidecar = ".poise/links/cent.json"
			put(doc, "One extra cent.\n")
			put("code.ts", "export function extra() {}")
			put("test.ts", "// Only the discovery stub reads this")
			want := "One extra cent.\n"
			discover := func(scan Scan) (Findings, error) {
				if scan.Sources != nil {
					return Findings{Candidates: []Candidate{
						{Kind: "symbol", Target: Target{Path: "code.ts", Name: "extra"}},
						{Kind: "test", Target: Target{Path: "test.ts", Name: "one cent", Runner: "vitest"}},
					}}, nil
				}
				if !strings.Contains(scan.Overlay[doc], "<!--p:cent-->") || scan.Overlay[sidecar] == "" {
					t.Fatal("missing prospective graph")
				}
				if _, err := os.Stat(filepath.Join(dir, sidecar)); !os.IsNotExist(err) {
					t.Fatal("sidecar persisted too early")
				}
				// Independently inspect the proposed bytes in a fresh checkout.
				projected := t.TempDir()
				if err := os.CopyFS(projected, os.DirFS(dir)); err != nil {
					t.Fatal(err)
				}
				for path, text := range scan.Overlay {
					if err := os.WriteFile(filepath.Join(projected, path), []byte(text), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				g, err := Inspect(projected)
				if err != nil {
					t.Fatal(err)
				}
				switch change {
				case "snapshot":
					g.Snapshots = nil
				case "document":
					want = "Concurrent edit"
					put(doc, want)
				case "target":
					put("code.ts", "// changed")
				case "sidecar":
					put(sidecar, "{}")
				}
				return Findings{Snapshots: g.Snapshots}, nil
			}
			_, err := Link(dir, LinkOptions{
				File: doc, Line: 1, ID: "cent", Code: []string{"code.ts"},
				Tests: []string{"test.ts"}, Discover: discover,
			})
			if err == nil {
				t.Fatal("accepted inconsistent checkout")
			}
			if raw, e := os.ReadFile(filepath.Join(dir, doc)); e != nil || string(raw) != want {
				t.Fatal(string(raw), e)
			}
			raw, e := os.ReadFile(filepath.Join(dir, sidecar))
			if change == "sidecar" {
				if e != nil || string(raw) != "{}" {
					t.Fatal("overwrote concurrent sidecar", e)
				}
			} else if !os.IsNotExist(e) {
				t.Fatal("unexpected sidecar", e)
			}
		})
	}
}
