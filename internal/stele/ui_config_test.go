package stele

import (
	"bytes"
	"encoding/json"
	"slices"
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

// rejectsEveryCommand writes a configuration and expects the commands to stop
// with exit code 2 and the message.
func rejectsEveryCommand(t *testing.T, root, targets, ui, want string) {
	t.Helper()
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		targets+`"ui": `+ui+`}`)
	for _, command := range [][]string{{"verify"}, {"ui", "show"}, {"index"}, {"ui", "map"}, {"ui", "map", "check"}} {
		var stdout, stderr bytes.Buffer
		arguments := append(slices.Clone(command), "--root", root)
		if command[0] != "ui" || command[1] != "map" {
			arguments = append(arguments, "--change", "checkout")
		}
		if code := Run(arguments, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), want) ||
			strings.Contains(stdout.String(), "ui map") {
			t.Fatalf("%v with %s = %d\n%s%s", command, ui, code, stdout.String(), stderr.String())
		}
	}
}

const configTargets = `"targets": {"a": {"paths": ["web/**"]}, "b": {"paths": ["mobile/**"]},
  "c": {"paths": ["e2e/**"], "evidenceOnly": true}}, `

// @verifies scn.appmap.dc2eb084a8c3.unit
func TestUIConfigRejectsInvalidTargetsOfAnApp(t *testing.T) {
	root := discoveredFixture(t)
	for _, test := range [][2]string{
		{
			`{"apps": {"declare": [{"path": "ops/admin", "targets": ["a", "z"]}]}}`,
			`ui.apps.declare[0].targets: "z" is not a target in stele.config.json (configured targets: a, b, c)`,
		},
		{
			`{"apps": {"declare": [{"path": "ops/admin", "targets": ["c"]}]}}`,
			`ui.apps.declare[0].targets: "c" is an evidenceOnly target, which has no screens`,
		},
		{
			`{"apps": {"declare": [{"path": "ops/admin", "targets": []}]}}`,
			"ui.apps.declare[0].targets: the list is empty",
		},
		{
			`{"apps": {"declare": [{"path": "ops/other"}, {"path": "ops/admin", "targets": ["a", "b", "a"]}]}}`,
			`ui.apps.declare[1].targets: "a" is listed twice`,
		},
	} {
		rejectsEveryCommand(t, root, configTargets, test[0], test[1])
	}
	// A project that configures no targets cannot list any.
	rejectsEveryCommand(t, root, "", `{"apps": {"declare": [{"path": "ops/admin", "targets": ["a"]}]}}`,
		"ui.apps.declare[0].targets: stele.config.json configures no targets")
	// Valid targets are accepted.
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		configTargets+`"ui": {"apps": {"declare": [{"path": "ops/admin", "targets": ["b", "a"]}]}}}`)
	if code := Run([]string{"ui", "map", "--root", root}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("valid targets = %d", code)
	}
}

// @verifies scn.appmap.66df68068d76.unit
func TestUIConfigRejectsInvalidProgramsOfTargets(t *testing.T) {
	root := discoveredFixture(t)
	for _, test := range [][2]string{
		{
			`{"replay": {"command": ["run"], "targets": {"z": {"command": ["run"]}}}}`,
			"replay.targets.z names a target that stele.config.json does not configure (configured targets: a, b, c)",
		},
		{
			`{"replay": {"command": ["run"], "targets": {"a": {"command": []}}}}`,
			"replay.targets.a.command must list the program and its arguments",
		},
		{
			`{"adapter": {"command": ["run"], "targets": {"b": {"command": [" "]}}}}`,
			"adapter.targets.b.command must list the program and its arguments",
		},
		{
			`{"adapter": {"command": ["run"], "targets": {"nope": {"command": ["run"]}}}}`,
			"adapter.targets.nope names a target",
		},
		{
			`{"adapter": {"command": ["run"], "targets": {"a": {"command": ["run"], "shell": true}}}}`,
			`unknown field "shell"`,
		},
		{
			`{"replay": {"command": [" "], "targets": {"a": {"command": ["run"]}}}}`,
			"replay.command must list the program and its arguments",
		},
		{`{"replay": {"targets": {}}}`, "replay.command must list the program and its arguments"},
	} {
		rejectsEveryCommand(t, root, configTargets, test[0], test[1])
	}
	// A program for each target replaces the single command, and a target without one falls back to it.
	config, err := parseUIConfig([]byte(`{"replay": {"targets": {"a": {"command": ["web-runner"]}}},
	  "adapter": {"command": ["adapter"], "targets": {"b": {"command": ["mobile-adapter", "x"]}}}}`),
		mustTargets(t, configTargets))
	if err != nil {
		t.Fatal(err)
	}
	if got := config.targetReplayCommand("a"); !slices.Equal(got, []string{"web-runner"}) ||
		config.targetReplayCommand("b") != nil || config.replayCommand() != nil {
		t.Fatalf("replay commands = %v", got)
	}
	if !slices.Equal(config.targetCommand("b"), []string{"mobile-adapter", "x"}) ||
		!slices.Equal(config.targetCommand("a"), []string{"adapter"}) || !slices.Equal(config.targetCommand(""),
		[]string{"adapter"}) {
		t.Fatal("adapter commands")
	}
	if config := (*UiConfig)(nil); config.targetCommand("a") != nil || config.targetReplayCommand("a") != nil {
		t.Fatal("a missing configuration has programs")
	}
	if config := (&UiConfig{Adapter: &UiAdapterConfig{Command: []string{"x"}}, Replay: &UiReplayConfig{
		Command: []string{"y"},
	}}); !slices.Equal(config.targetCommand("a"), []string{"x"}) || !slices.Equal(config.targetReplayCommand("a"),
		[]string{"y"}) {
		t.Fatal("the single commands serve a target")
	}
}

// mustTargets parses the targets of a configuration fragment.
func mustTargets(t *testing.T, fragment string) *projectTargets {
	t.Helper()
	var config struct {
		Targets map[string]json.RawMessage `json:"targets"`
	}
	if err := json.Unmarshal([]byte("{"+strings.TrimSuffix(strings.TrimSpace(fragment), ",")+"}"),
		&config); err != nil {
		t.Fatal(err)
	}
	targets, err := parseProjectTargets(config.Targets)
	if err != nil {
		t.Fatal(err)
	}
	return targets
}
