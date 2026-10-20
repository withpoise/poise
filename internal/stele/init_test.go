package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @verifies scn.init.e841b29256e0.unit
func TestInitializeIsIdempotent(t *testing.T) {
	root := fixtureRoot(t)
	created, err := Initialize(root, "example")
	if err != nil || len(created) != 1+len(steleSkills) {
		t.Fatalf("first Initialize() = %#v, %v", created, err)
	}
	created, err = Initialize(root, "example")
	if err != nil || len(created) != 0 {
		t.Fatalf("second Initialize() = %#v, %v", created, err)
	}
}

func TestInitializeReportsFilesystemFailures(t *testing.T) {
	t.Run("config encoding", func(t *testing.T) {
		original := marshalConfig
		t.Cleanup(func() { marshalConfig = original })
		marshalConfig = func(any, string, string) ([]byte, error) { return nil, errors.New("encoding failed") }
		if _, err := Initialize(fixtureRoot(t), "example"); err == nil {
			t.Fatal("expected config encoding error")
		}
	})

	t.Run("config", func(t *testing.T) {
		if _, err := Initialize(filepath.Join(fixtureRoot(t), "missing"), "example"); err == nil {
			t.Fatal("expected config write error")
		}
	})

	t.Run("template read", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "stele.config.json", "{}")
		original := readSkillTemplate
		t.Cleanup(func() { readSkillTemplate = original })
		readSkillTemplate = func(string) ([]byte, error) { return nil, errors.New("template failed") }
		if _, err := Initialize(root, "example"); err == nil {
			t.Fatal("expected template read error")
		}
	})

	t.Run("skill directory", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "stele.config.json", "{}")
		writeFixture(t, root, ".agents", "blocking file")
		if _, err := Initialize(root, "example"); err == nil {
			t.Fatal("expected skill directory error")
		}
	})

	t.Run("skill file", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "stele.config.json", "{}")
		destination := filepath.Join(root, ".agents", "skills", "stele-plan", "SKILL.md")
		if err := os.MkdirAll(destination, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := Initialize(root, "example"); err == nil {
			t.Fatal("expected skill write error")
		}
	})

	t.Run("artifacts directory", func(t *testing.T) {
		root := fixtureRoot(t)
		if _, err := Initialize(root, "example"); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, "artifacts")); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "artifacts", "blocking file")
		if _, err := Initialize(root, "example"); err == nil {
			t.Fatal("expected artifacts directory error")
		}
	})
}

// installedSkill initializes a project and returns the body of an installed skill.
func installedSkill(t *testing.T, name string) string {
	t.Helper()
	root := fixtureRoot(t)
	if _, err := Initialize(root, ""); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, ".agents", "skills", name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// assertOrdered fails unless every step appears in the skill after the previous one.
func assertOrdered(t *testing.T, skill string, steps ...string) {
	t.Helper()
	position := 0
	for _, step := range steps {
		index := strings.Index(skill[position:], step)
		if index < 0 {
			t.Fatalf("step %q is missing or out of order in:\n%s", step, skill)
		}
		position += index + len(step)
	}
}

// @verifies scn.lifecycle.5a216e97cca6.unit
func TestProposeSkillOrdersPlanningSteps(t *testing.T) {
	skill := installedSkill(t, "stele-propose")
	assertOrdered(t, skill,
		"name: stele-propose",
		"do not write implementation code",
		"`openspec-propose` skill",
		"`stele` schema, its `verification` artifact",
		"`stele ids --change <change>`",
		"`stele-plan` skill",
		"`stele verify --stage proposal --change <change>`",
		`"Plan ready. Ask me to apply the change; I'll show the levels to confirm first."`,
	)
}

// @verifies scn.lifecycle.b91a6d6dd399.unit
func TestApplySkillConfirmsBeforeDelegating(t *testing.T) {
	skill := installedSkill(t, "stele-apply")
	assertOrdered(t, skill,
		"name: stele-apply",
		"approval step in the `stele-plan` skill",
		"show the verification levels",
		"only after an explicit yes",
		"Never treat the request to apply as confirmation",
		"`openspec-apply-change` skill",
		"`@implements` and `@verifies` anchors",
		"`stele validate --change <change>`",
	)
}

// @verifies scn.lifecycle.08814fe1e646.unit
func TestArchiveSkillGatesOnTheArchiveDryRun(t *testing.T) {
	skill := installedSkill(t, "stele-archive")
	assertOrdered(t, skill,
		"name: stele-archive",
		"`stele archive --change <change> --dry-run`",
		"If it is blocked, report the blockers and stop",
		"`stele open --change <change> --phase implementation`",
		"Never approve the plan or the review yourself",
		"Only after their explicit yes",
		"`stele archive --change <change> --confirmed-in-chat --expect-digest <digest>`",
		"`openspec-archive-change` skill",
		"`stele validate --specs`",
	)
}

// @verifies scn.specannotation.3baa32066f7a.unit
func TestArchiveSkillLeavesTheRepairToStele(t *testing.T) {
	skill := installedSkill(t, "stele-archive")
	assertOrdered(t, skill,
		"1. Run `stele archive --change <change> --dry-run`",
		"3. When the dry run says the change can be archived",
		"restores the annotation and targets with `stele annotate --specs --targets-from` itself",
		"never archive with OpenSpec directly",
		"4. Run `stele validate --specs`",
	)
	if strings.Count(skill, "stele validate --specs") != 1 ||
		strings.Contains(skill, "Use the `openspec-archive-change`") {
		t.Fatalf("the skill archives through OpenSpec or validates more than once:\n%s", skill)
	}
}

// @verifies scn.specannotation.dfe775967c44.unit
func TestInitAnnotatesExistingSpecificationsOnce(t *testing.T) {
	stubOpenSpecSetup(t, nil, nil)
	root := fixtureRoot(t)
	archived := "openspec/changes/archive/2026-01-01-old/specs/old/spec.md"
	writeFixture(t, root, "openspec/specs/demo/spec.md", "# demo Specification\n")
	writeFixture(t, root, "openspec/changes/active/specs/demo/spec.md", "## ADDED Requirements\n")
	writeFixture(t, root, "openspec/changes/active/specs/other/spec.md", "## ADDED Requirements\r\n")
	writeFixture(t, root, archived, "## ADDED Requirements\n")

	code, stdout, stderr := runCommand(t, "init", "--root", root)
	if code != 0 {
		t.Fatalf("init = %d, %q, %q", code, stdout, stderr)
	}
	for _, path := range []string{
		"openspec/specs/demo/spec.md",
		"openspec/changes/active/specs/demo/spec.md",
		"openspec/changes/active/specs/other/spec.md",
	} {
		if !strings.Contains(stdout, path) || !strings.HasPrefix(readTestFile(t, root, path), "<!-- stele: spec v") {
			t.Fatalf("init did not annotate and list %s: %q", path, stdout)
		}
	}
	if readTestFile(t, root, archived) != "## ADDED Requirements\n" || strings.Contains(stdout, "2026-01-01-old") {
		t.Fatalf("init changed the archived change: %q", stdout)
	}
	before := readTestFile(t, root, "openspec/changes/active/specs/other/spec.md")
	code, stdout, _ = runCommand(t, "init", "--root", root)
	if code != 0 || !strings.Contains(stdout, "Stele is already initialized.") ||
		readTestFile(t, root, "openspec/changes/active/specs/other/spec.md") != before {
		t.Fatalf("second init = %d, %q", code, stdout)
	}

	created, err := Initialize(root, "")
	if err != nil || len(created) != 0 {
		t.Fatalf("Initialize after init = %#v, %v", created, err)
	}
}

func TestInitWarnsAboutBrokenAnnotations(t *testing.T) {
	stubOpenSpecSetup(t, nil, nil)
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", "<!-- stele: spec v1 --> oops\n")
	code, stdout, stderr := runCommand(t, "init", "--root", root)
	if code != 0 || !strings.Contains(stderr, "warning: openspec/specs/demo/spec.md has a malformed") {
		t.Fatalf("init with a malformed annotation = %d, %q, %q", code, stdout, stderr)
	}

	original := readSpecFile
	t.Cleanup(func() { readSpecFile = original })
	readSpecFile = func(string) ([]byte, error) { return nil, errors.New("read failed") }
	if _, err := Initialize(root, ""); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("Initialize with an unreadable spec = %v", err)
	}
}

// lifecycleDelegates maps each lifecycle skill to the OpenSpec skill it uses.
var lifecycleDelegates = map[string]string{
	"stele-propose": "openspec-propose",
	"stele-apply":   "openspec-apply-change",
	"stele-archive": "openspec-archive-change",
}

// @verifies scn.lifecycle.5df1b597ff80.unit
func TestLifecycleSkillsStayThin(t *testing.T) {
	forbidden := []string{"schemaVersion", "linkage-plan", "#selector", "Verification-ID:", "evidence ID"}
	for skillName, openSpecName := range lifecycleDelegates {
		skill := installedSkill(t, skillName)
		for _, term := range forbidden {
			if strings.Contains(skill, term) {
				t.Fatalf("%s describes plan-format details (%q)", skillName, term)
			}
		}
		if steps := countOrderedSteps(t, skillName, skill); steps < 3 ||
			!strings.Contains(skill, "`"+openSpecName+"` skill") {
			t.Fatalf("%s does not delegate in ordered steps to %s:\n%s", skillName, openSpecName, skill)
		}
		assertNoCopiedText(t, skillName, skill, openSpecName)
	}
}

// countOrderedSteps counts the numbered steps of a skill body and fails on any
// other content besides the title and the planning-only note.
func countOrderedSteps(t *testing.T, skillName, skill string) int {
	t.Helper()
	body := skill[strings.Index(skill[3:], "---")+6:]
	steps := 0
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		switch {
		case line == "", strings.HasPrefix(line, "# "), strings.HasPrefix(line, "Planning only:"):
		case len(line) > 3 && line[0] >= '1' && line[0] <= '9' && line[1] == '.':
			steps++
		default:
			t.Fatalf("%s has a line that is not an ordered step: %q", skillName, line)
		}
	}
	return steps
}

// assertNoCopiedText compares a skill with the OpenSpec skill installed in this
// repository and fails on any shared line of real content.
func assertNoCopiedText(t *testing.T, skillName, skill, openSpecName string) {
	t.Helper()
	reference, err := os.ReadFile(filepath.Join("..", "..", ".agents", "skills", openSpecName, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(reference), "\n") {
		line = strings.TrimSpace(line)
		if len(line) >= 30 && strings.Contains(skill, line) {
			t.Fatalf("%s copies OpenSpec skill text: %q", skillName, line)
		}
	}
}

// @verifies scn.verificationstrategy.ae3908d7cf45.unit
func TestPlanningSkillGuidesGenericWording(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	for _, guidance := range []string{
		"describes the system's behavior generically, with no mock domain data",
		`"a change C", "screens A and B", "a flow of three steps", "a key K"`,
		"Keep a concrete value only when its exact value is the behavior: file names, routes, flags, " +
			"field names, status names, labels, event names, exit codes, and counts that a test asserts.",
	} {
		if !strings.Contains(skill, guidance) {
			t.Fatalf("stele-plan lacks %q:\n%s", guidance, skill)
		}
	}
}

// @verifies scn.verificationstrategy.b730dc74e02a.unit
func TestPlanningSkillKeepsExampleDataOutOfSpecs(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	assertOrdered(t, skill,
		"## Identities",
		"## Specification wording",
		"Invented example data belongs in test fixtures, tests, and documentation walkthroughs, "+
			"never in the specification.",
		"A fixture's domain is test detail: in a specification it adds noise and lets unrelated or "+
			"private naming leak in.",
		"## Levels",
	)
}

// @verifies scn.verificationstrategy.f60e81cbfa96.unit
func TestPlanningSkillContainsStrategyGuidance(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	for _, guidance := range []string{
		"**unit**: calls code directly, in process",
		"**integration**: exercises the code together with one real outside tool or service",
		"**e2e**: uses the real product through its user-facing entry point",
		"rationale that names the risk it covers and why its level is the lowest convincing one",
		"Add a second level only for a distinct risk",
		"`AGENTS.md`, `CLAUDE.md`, installed skills, and existing code and test layout",
		"Placement is advisory: Stele never checks it.",
		`"schemaVersion": 2`,
		`"evidence": [`,
		`"id": "scn.todo.0a1b2c3d4e5f.unit"`,
		"`.unit.2`",
		"never write an `approval`",
		"`stele plan migrate --change <change>`",
	} {
		if !strings.Contains(skill, guidance) {
			t.Fatalf("stele-plan lacks %q:\n%s", guidance, skill)
		}
	}
}

// @verifies scn.verificationstrategy.1ca6af4620e9.unit
func TestPlanningSkillGuidesTargets(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	for _, guidance := range []string{
		"Targets are optional: without them a specification describes the project itself.",
		"**Behavior differences go in the specification**, as separate scenarios narrowed with a `Targets:` line",
		"**Testing differences go in the plan**, as evidence levels per target",
		"`scn.share.3c4d5e6f7a8b.ios.unit`",
		`"target": "android"`,
		"**Replicas**: the same behavior built for several targets",
		"**Split**: one behavior divided over parts",
		"A contract requirement lists both sides, and each proves its own side",
		"**Journey**: an end-to-end flow across everything, narrowed to a `system` target that is `evidenceOnly`",
	} {
		if !strings.Contains(skill, guidance) {
			t.Fatalf("stele-plan lacks %q:\n%s", guidance, skill)
		}
	}
	assertOrdered(t, skill, "## The plan", "## Targets", "## Approval")
}

// @verifies scn.uiverification.02baa6bd8b1e.unit
func TestPlanningSkillGuidesUIVerification(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	assertOrdered(t, skill,
		"## UI verification",
		"Never add one OpenSpec scenario per screen or component",
		"List only the variants that carry distinct risk",
		"run `stele ui ids --change <change>`. Never write a UI identity by hand.",
		"A capture never replaces behavioral evidence.",
		"UI mapping approval is separate from level approval.",
		"Run `stele ui approve --change <change> --show`",
		"Show the UI review digest it printed.",
		`Ask: "Approve these UI mappings?"`,
		"Only after an explicit yes, run `stele ui approve --change <change> --confirmed-in-chat "+
			"--expect-digest <digest>` with the digest you showed.",
		"## Version 1 plans",
	)
}

// @verifies scn.verificationstrategy.17786fd23375.unit
func TestPlanningSkillDescribesConversationalApproval(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	assertOrdered(t, skill,
		"## Approval",
		"UI mapping approval is separate from level approval.",
		"Run `stele ui approve --change <change> --show`",
		"`stele ui approve --change <change> --confirmed-in-chat --expect-digest <digest>`",
	)
	assertOrdered(t, skill,
		"## Approval",
		"Run `stele approve --change <change> --show`",
		"`PLAN_UNAPPROVED` or `PLAN_APPROVAL_STALE`",
		"For a plan of more than 20 such entries, run `stele approve --change <change> --show --group requirement`",
		"scenario, level, why, and suggested placement",
		"Show the review digest.",
		"`stele approve --change <change> --group requirement`",
		`"Approve these levels and start implementing?"`,
		"Only after an explicit yes, run `stele approve --change <change> --confirmed-in-chat "+
			"--expect-digest <digest>`",
		"`--requirement`, `--capability`, `--level`, or `--target`",
		"`--skip <evidence-id>`",
		"Every decision changes the digest",
		"requires a human to approve, ask the human to approve",
		"Never work around the refusal.",
		"`openspec-update-change` workflow",
		"ask again",
		"Never approve silently, and never treat a request to apply or implement as approval.",
	)
	verify := installedSkill(t, "stele-verify")
	for _, rule := range []string{"LINK_EVIDENCE_MISSING", "ANCHOR_EVIDENCE_UNPLANNED", "PLAN_APPROVAL_STALE"} {
		if !strings.Contains(verify, rule) {
			t.Fatalf("stele-verify lacks %s", rule)
		}
	}
}

// @verifies scn.verificationstrategy.4377fdfc72bc.unit
func TestPlanningSkillKeepsThePlanOutOfTheDesign(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	assertOrdered(t, skill,
		"## The plan",
		"`openspec/changes/<change>/linkage-plan.json` is the only record of the change's evidence entries "+
			"and their approval.",
		"Never copy the entries into `design.md` as a verification table, and never write an approval state there.",
		"discuss verification strategy there only where it explains a design decision",
		"## Approval",
		"It records the decision in `linkage-plan.json` and `approval-log.json`; there is nothing else to mark.",
	)
	for _, removed := range []string{"Record the verification table", "design table", "proposed, awaiting approval"} {
		if strings.Contains(skill, removed) {
			t.Fatalf("stele-plan still contains %q:\n%s", removed, skill)
		}
	}
}

// @verifies scn.verificationstrategy.9dad8263a6c0.unit
func TestInitializeKeepsProjectSkills(t *testing.T) {
	root := fixtureRoot(t)
	if _, err := Initialize(root, ""); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, ".agents/skills/team-placement/SKILL.md", "# Team placement\n")
	writeFixture(t, root, ".agents/skills/stele-plan/SKILL.md", "# Customized plan skill\n")
	created, err := Initialize(root, "")
	if err != nil || len(created) != 0 {
		t.Fatalf("second Initialize() = %#v, %v", created, err)
	}
	if readTestFile(t, root, ".agents/skills/team-placement/SKILL.md") != "# Team placement\n" ||
		readTestFile(t, root, ".agents/skills/stele-plan/SKILL.md") != "# Customized plan skill\n" {
		t.Fatal("Initialize changed existing skills")
	}
}

// @verifies scn.approvalpolicy.f6d72fc424dc.unit
func TestPlanningSkillGuidesTheApprovalPolicy(t *testing.T) {
	skill := installedSkill(t, "stele-plan")
	for _, guidance := range []string{
		"## Approval policy",
		"Skip this section unless `stele.config.json` sets `approvalPolicy`.",
		"run `stele approve --change <change> --show` and read its \"Approval policy\" part",
		"run `stele classify --change <change>`",
		"If the evaluation allows `policy`, run `stele approve --change <change> --policy --expect-digest <digest>`",
		"If the evaluation allows only `agent-confirmed`, use the conversational approval",
		"If only `ui` and `cli` are allowed, hand the approval to the human",
		"tell the human which rule or rating allowed it, and that the implementation review and the archive stay " +
			"with a person",
		"Never edit `approvalPolicy`, the classifier command, or a classification, never override a rating, " +
			"and never loosen a rule",
	} {
		if !strings.Contains(skill, guidance) {
			t.Fatalf("stele-plan lacks %q:\n%s", guidance, skill)
		}
	}
	assertOrdered(t, skill, "## Approval\n", "## Approval policy", "## UI verification")
	section := skill[strings.Index(skill, "## Approval policy"):strings.Index(skill, "## UI verification")]
	for _, forbidden := range []string{"schemaVersion", "linkage-plan.json", "rationale"} {
		if strings.Contains(section, forbidden) {
			t.Fatalf("the policy steps carry plan-format details (%q):\n%s", forbidden, section)
		}
	}
}
