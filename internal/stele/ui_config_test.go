package stele

import (
	"bytes"
	"strings"
	"testing"
)

// @verifies scn.designcoverage.8740b069c049.unit
func TestUIConfigRejectsAnInvalidDesignCoveragePolicy(t *testing.T) {
	root := discoveredFixture(t)
	for config, want := range map[string]string{
		`{"missing": "always"}`: `ui.designCoverage.missing must be required or optional, not "always"`,
		`{"strict": true}`:      `unknown field "strict"`,
	} {
		writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
			`"ui": {"designCoverage": `+config+`}}`)
		for _, command := range [][]string{{"verify"}, {"ui", "show"}, {"index"}} {
			var stdout, stderr bytes.Buffer
			code := Run(append(command, "--change", "checkout", "--root", root), &stdout, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), want) {
				t.Fatalf("%s with %s = %d\n%s%s", command, config, code, stdout.String(), stderr.String())
			}
		}
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"designCoverage": {}}}`)
	code := Run([]string{"verify", "--change", "checkout", "--root", root}, &bytes.Buffer{}, &bytes.Buffer{})
	if code == 2 {
		t.Fatal("an empty designCoverage object was rejected")
	}

	// A scope's policy is checked with the plan.
	for _, test := range []struct {
		policy UiDesignCoveragePolicy
		want   string
	}{
		{
			UiDesignCoveragePolicy{Variants: map[string]string{"sepia": "optional"}},
			`field designCoverage.variants names variant "sepia", which the scope does not plan`,
		},
		{
			UiDesignCoveragePolicy{Missing: "sometimes"},
			`field designCoverage.missing must be required or optional, not "sometimes"`,
		},
		{
			UiDesignCoveragePolicy{Variants: map[string]string{"light-wide": "always"}},
			`field designCoverage.variants.light-wide must be required or optional, not "always"`,
		},
	} {
		scope := flowScope(root)
		scope.DesignCoverage = &test.policy
		writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
		found := uiDiagnostics(verifyUI(t, root, "proposal", nil), "UI_PLAN_INVALID")
		if len(found) != 1 || pointerValue(found[0].IdentityID) != uiFlowScope ||
			found[0].Message != "UI scope "+uiFlowScope+" is invalid: "+test.want+"." {
			t.Fatalf("findings = %#v", found)
		}
	}
}

// @verifies scn.appmap.f76a2b7a5ce4.unit
func TestUIConfigRejectsAnInvalidAppsConfiguration(t *testing.T) {
	root := discoveredFixture(t)
	for _, test := range [][2]string{
		{
			`{"apps": {"declare": [{"path": "ops/admin"}, {"path": "tools/admin"}]}}`,
			`ui.apps.declare[1]: the app id "admin" is already used by ops/admin`,
		},
		{
			`{"apps": {"declare": [{"path": "ops"}, {"path": "ops/admin"}]}}`,
			"ui.apps.declare[1]: the path ops/admin lies at or below the app at ops",
		},
		{`{"apps": {"declare": [{"path": "/ops/admin"}]}}`, "ui.apps.declare[0]: the path must be relative"},
		{`{"apps": {"declare": [{"path": "ops/admin", "colour": "red"}]}}`, `unknown field "colour"`},
		{`{"replay": {"command": []}}`, "replay.command must list the program and its arguments"},
	} {
		config, want := test[0], test[1]
		writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
			`"ui": `+config+`}`)
		for _, command := range [][]string{{"verify"}, {"ui", "show"}, {"index"}, {"ui", "map"}, {
			"ui", "map",
			"check",
		}} {
			var stdout, stderr bytes.Buffer
			code := Run(append(command, "--change", "checkout", "--root", root), &stdout, &stderr)
			if command[0] == "ui" && len(command) > 1 && command[1] == "map" {
				code = Run(append(command, "--root", root), &stdout, &stderr)
			}
			if code != 2 || !strings.Contains(stderr.String(), want) || strings.Contains(stdout.String(), "ui map") {
				t.Fatalf("%v with %s = %d\n%s%s", command, config, code, stdout.String(), stderr.String())
			}
		}
	}
	if config := (*UiConfig)(nil); config.appsConfig() != nil || config.replayCommand() != nil {
		t.Fatal("a missing configuration has apps or a runner")
	}
	if config := (&UiConfig{Replay: &UiReplayConfig{Command: []string{
		"runner",
		"x",
	}}}); len(config.replayCommand()) != 2 {
		t.Fatal("the runner command is lost")
	}
}
