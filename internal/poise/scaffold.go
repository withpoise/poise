package poise

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

const adapterHelp = "poise adapter guide [android|e2e|cypress|xcuitest] [--json]\npoise adapter list\n" +
	"poise adapter add cypress\npoise adapter add xcuitest --scheme NAME --destination DEVICE\n" +
	"poise adapter create NAME\npoise adapter add NAME " +
	"--from FILE.mjs [--input FILE] [--coverage-root DIR] [--option KEY=VALUE] [--dry-run]"

const journeyHelp = "poise journey add ID --runner NAME --test " +
	"\"FILE#TEST\" [--suite NAME] [--name TITLE] [--rule ID] [--observation NAME] [--dry-run]"

var (
	presets  = []string{"cypress", "xcuitest"}
	builtins = []string{"node", "vitest", "playwright"}
)

func (c Client) asset(file string) string {
	require(c.Assets != nil, "missing CLI templates")
	return string(take(fs.ReadFile(c.Assets, file)))
}

func (c Client) guide(args []string) object {
	names := []string{"android", "e2e", "cypress", "xcuitest"}
	guide := c.asset("ADAPTERS.md")
	result := object{
		"version": 1, "examples": names, "optionalCapabilities": object{
			"coverage": object{
				"request": object{"roots": []string{"src"}},
				"result":  object{"files": []string{"src/item.ts"}},
			},
		},
		"requestExample": object{
			"version": 1, "test": object{"runner": "local", "path": "tests/cart.txt", "name": "place order"},
			"options": object{}, "artifacts": "/project/.poise/.local/runs/run-EXAMPLE",
		},
		"resultSchema": decode[object]([]byte(c.asset("schema/adapter-result.schema.json"))),
	}
	if len(args) > 0 {
		name := args[0]
		require(len(args) == 1 && slices.Contains(names, name), adapterHelp)
		folder := "recipes/"
		if slices.Contains(presets, name) {
			folder = "adapters/"
		}
		source := c.asset(folder + name + ".mjs")
		result["example"] = object{"name": name, "source": source}
		guide += "\n## " + name + " example module\n\n```js\n" + source + "```\n"
	}
	result["message"] = guide
	return result
}

func (c Client) example(args []string) object {
	require(len(args) >= 2 && len(args) <= 3 && slices.Contains([]string{"hotel", "journeys", "anchors", "chat"},
		args[1]),
		"Usage: poise init --example hotel|anchors|journeys|chat [PATH]")
	dir := "."
	if len(args) == 3 {
		dir = args[2]
	}
	checked(os.MkdirAll(dir, 0o755))
	w := openWorkspace(dir, c)
	defer w.close()
	template := "example/" + args[1]
	sub := take(fs.Sub(c.Assets, template))
	for _, d := range take(os.ReadDir(dir)) {
		if _, err := fs.Stat(sub, strings.ToLower(d.Name())); err == nil && !strings.EqualFold(d.Name(), "README.md") {
			require(false, "Already exists: %s. Choose a new directory for the example.", d.Name())
		}
	}
	repo := uniqueID(args[1])
	checked(fs.WalkDir(sub, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || file == "." || file == "README.md" {
			return err
		}
		if d.IsDir() {
			return w.setupDirectory(file, true)
		}
		body := c.asset(template + "/" + file)
		if file == configPath {
			row := decode[object]([]byte(body))
			row["repo"] = repo
			body = pretty(row)
		}
		return w.writeNew(file, body, 0o644)
	}))
	w.loadGraph(nil)
	return object{"root": w.dir, "repo": repo}
}

func idForTemplate(id string) {
	require(identifier.MatchString(id) && id != "constructor" && id != "prototype",
		"Use a lowercase ID starting with a letter.")
}

func (w *workspace) saveNew(file, text string, config object, dry bool) string {
	require(!w.exists(file), "Already exists: %s", file)
	writes := map[string]string{file: text}
	if config != nil {
		writes[configPath] = pretty(config)
		w.authoring = true
	}
	w.plan(writes)
	if dry {
		return "Would add " + file
	}
	w.commit(writes)
	return "Added " + file
}

func (w *workspace) addJourney(args []string) object {
	if len(args) == 0 || args[0] == "--help" {
		return object{"message": journeyHelp}
	}
	require(len(args) > 1 && args[0] == "add", journeyHelp)
	id := args[1]
	idForTemplate(id)
	f := parse(args[2:], "runner test name suite+ rule+ observation dry-run?")
	file, title, ok := strings.Cut(f.one("test"), "#")
	require(ok && file != "" && strings.TrimSpace(title) != "" && f.has("runner") && !f.has(""), journeyHelp)
	test := object{"runner": f.one("runner"), "path": file, "name": title}
	if f.has("suite") {
		test["suite"] = f["suite"]
	}
	if f.has("name") {
		title = f.one("name")
	}
	rules := append([]string{}, f["rule"]...)
	step := object{"id": id + "_step", "action": title, "rules": rules}
	if o := f.one("observation"); o != "" {
		require(len(rules) > 0, "An observation needs --rule ID.")
		step["outcomes"] = []object{{
			"id": id + "_outcome", "name": o, "rules": rules, "observation": o,
			"occurrences": 1,
		}}
	}
	journey := object{"id": id, "name": title, "test": test, "steps": []object{step}}
	dest := ".poise/journeys/" + id + ".json"
	message := w.saveNew(dest, pretty(journey), nil, f.has("dry-run"))
	return object{"journey": journey, "path": dest, "dryRun": f.has("dry-run"), "message": message +
		"\nRun poise check --save in a trusted project."}
}

var cypressConfig = regexp.MustCompile(`^cypress\.config\.[cm]?[jt]s$`)

func (w *workspace) template(name string, f flags, create bool) (object, string) {
	inputs := f["input"]
	settings := object{}
	for _, option := range f["option"] {
		k, v, ok := strings.Cut(option, "=")
		require(ok && k != "" && v != "" && settings[k] == nil, adapterHelp)
		settings[k] = v
	}
	for _, k := range []string{"scheme", "destination"} {
		optional(settings, k, f.one(k))
	}
	a := object{"version": 1, "module": ".poise/adapters/" + name + ".mjs"}
	if len(settings) > 0 {
		a["options"] = settings
	}
	if f.has("coverage-root") {
		a["coverage"] = object{"roots": f["coverage-root"]}
	}
	var text string
	switch {
	case create:
		require(!f.has("from"), adapterHelp)
		text = w.asset("adapters/custom.mjs")
	case f.has("from"):
		require(path.Ext(f.one("from")) == ".mjs", "Use a local .mjs file.")
		text = string(take(os.ReadFile(f.one("from"))))
	default:
		require(slices.Contains(presets, name), adapterHelp)
		if name == "xcuitest" {
			require(settings["scheme"] != nil && settings["destination"] != nil, adapterHelp)
		}
		if name == "cypress" {
			for _, d := range take(os.ReadDir(w.dir)) {
				if cypressConfig.MatchString(d.Name()) {
					inputs = append(inputs, d.Name())
				}
			}
		}
		text = w.asset("adapters/" + name + ".mjs")
	}
	if len(inputs) > 0 {
		a["inputs"] = unique(inputs)
	}
	return a, text
}

func (w *workspace) adapter(args []string) object {
	if len(args) == 0 || args[0] == "--help" {
		return object{"message": adapterHelp}
	}
	if args[0] == "guide" {
		return w.guide(args[1:])
	}
	require(w.exists(configPath), "Run poise init first.")
	config := decode[object]([]byte(w.readFile(configPath)))
	installed := obj(config["adapters"])
	if installed == nil {
		installed = object{}
		config["adapters"] = installed
	}
	if len(args) == 1 && args[0] == "list" {
		names := slices.DeleteFunc(keys(installed), func(k string) bool { return slices.Contains(builtins, k) })
		text := strings.Join(names, ", ")
		if text == "" {
			text = "none"
		}
		return object{
			"builtins": builtins, "presets": presets, "installed": names,
			"message": "Built in: " + strings.Join(builtins, ", ") + "\nTemplates: " + strings.Join(presets, ", ") +
				"\nLocal: " + text,
		}
	}
	create := args[0] == "create"
	require(len(args) > 1 && (create || args[0] == "add"), adapterHelp)
	name := args[1]
	idForTemplate(name)
	require(!slices.Contains(builtins, name) && installed[name] == nil, "Already registered: %s", name)
	f := parse(args[2:], "input+ from option+ coverage-root+ scheme destination dry-run?")
	require(!f.has(""), adapterHelp)
	a, text := w.template(name, f, create)
	installed[name] = a
	message := w.saveNew(field(a, "module"), text, config, f.has("dry-run"))
	if create {
		message += "\nImplement the default function before running a check."
	}
	return object{
		"adapter": a, "dryRun": f.has("dry-run"), "name": name,
		"message": message + "\nLink a test with poise journey add ID --runner " + name + " --test \"FILE#TEST\".",
	}
}
