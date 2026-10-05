package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	appMapRecordVersion = 1
	// appMapRecordFile is the record of the app as the current specifications
	// leave it; a change keeps its own beside its specifications.
	appMapRecordFile = "openspec/app-map/record.jsonl"
	// appMapRecordTail is the path of a change's record below the change.
	appMapRecordTail = "app-map/record.jsonl"
	// appMapRecordDir is the folder of the current records, and
	// appMapRecordTailDir the folder of a change's records below the change.
	appMapRecordDir     = "openspec/app-map"
	appMapRecordTailDir = "app-map"
)

// targetRecordName is the file name of the record of a target.
func targetRecordName(target string) string {
	return "record." + target + ".jsonl"
}

// targetOfRecordName reads the target out of the file name of a target record,
// or reports that the name is not one.
func targetOfRecordName(name string) (string, bool) {
	target, found := strings.CutPrefix(name, "record.")
	if !found {
		return "", false
	}
	target, found = strings.CutSuffix(target, ".jsonl")
	return target, found && target != ""
}

// The kinds of entry of a record, in canonical order.
const (
	recordHeaderKind  = "header"
	recordScreenKind  = "screen"
	recordStateKind   = "state"
	recordEdgeKind    = "edge"
	recordFlowKind    = "flow"
	recordEntryKind   = "entry"
	recordCaptureKind = "capture"
)

var recordKinds = []string{
	recordHeaderKind, recordScreenKind, recordStateKind, recordEdgeKind, recordFlowKind, recordEntryKind,
	recordCaptureKind,
}

var (
	recordPresentations = []string{"modal", "sheet", "drawer", "popover", "inline"}
	recordActionKinds   = []string{"tap", "swipe", "back", "link", "system"}
)

// RecordSource is the code file a recorded screen lives in and the digest of
// that file when it was recorded.
type RecordSource struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// RecordImage is a capture image under artifacts/ui/.
type RecordImage struct {
	Ref       string `json:"ref"`
	Digest    string `json:"digest"`
	MediaType string `json:"mediaType"`
	Bytes     int64  `json:"bytes"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
}

// RecordAction is the action that triggers an edge: a kind and the label of
// what was acted on.
type RecordAction struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

// RecordStep is one step of a recorded flow: a screen and optionally one of
// its states.
type RecordStep struct {
	Screen string `json:"screen"`
	State  string `json:"state,omitempty"`
}

// RecordReplay is the flow file that replays a recorded flow and its digest.
type RecordReplay struct {
	File   string `json:"file"`
	Digest string `json:"digest"`
}

type recordHeader struct {
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schemaVersion"`
	Revision      string `json:"revision"`
	Explorer      string `json:"explorer"`
	Target        string `json:"target,omitempty"`
}

type recordScreen struct {
	Kind   string        `json:"kind"`
	ID     string        `json:"id"`
	Title  string        `json:"title"`
	Route  string        `json:"route,omitempty"`
	Source *RecordSource `json:"source,omitempty"`
}

type recordState struct {
	Kind         string `json:"kind"`
	Screen       string `json:"screen"`
	Key          string `json:"key"`
	Title        string `json:"title"`
	Presentation string `json:"presentation"`
}

type recordEdge struct {
	Kind   string       `json:"kind"`
	From   string       `json:"from"`
	To     string       `json:"to,omitempty"`
	Exit   string       `json:"exit,omitempty"`
	State  string       `json:"state,omitempty"`
	Action RecordAction `json:"action"`
}

type recordFlow struct {
	Kind     string        `json:"kind"`
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Category string        `json:"category,omitempty"`
	Steps    []RecordStep  `json:"steps"`
	Replay   *RecordReplay `json:"replay,omitempty"`
}

type recordEntry struct {
	Kind   string `json:"kind"`
	App    string `json:"app"`
	Screen string `json:"screen"`
}

type recordCapture struct {
	Kind     string      `json:"kind"`
	Screen   string      `json:"screen"`
	State    string      `json:"state,omitempty"`
	Flow     string      `json:"flow,omitempty"`
	Step     int         `json:"step,omitempty"`
	Revision string      `json:"revision"`
	Variant  string      `json:"variant"`
	Image    RecordImage `json:"image"`
}

// appMapRecord is a parsed record: its entries by kind in file order, with
// the line each one was read from.
type appMapRecord struct {
	header   recordHeader
	screens  []recordScreen
	states   []recordState
	edges    []recordEdge
	flows    []recordFlow
	entries  []recordEntry
	captures []recordCapture
	lines    []recordLine
	// kindLines lists, per entry kind, the line of each entry in file order.
	kindLines map[string][]int
}

// recordLine is one entry as it will be written: its kind rank, sort key,
// and canonical text.
type recordLine struct {
	rank int
	key  string
	text string
	// number is the line the entry was read from.
	number int
}

// recordProblem is one reason a record is invalid, with the line it was found
// on. Fixable problems are the ones `stele ui map normalize` repairs: the
// form and the order of lines.
type recordProblem struct {
	Line    int
	Message string
	Fixable bool
}

func (problem recordProblem) String() string {
	return fmt.Sprintf("line %d: %s", problem.Line, problem.Message)
}

// recordPathProblem explains why a path of a record is not a safe
// workspace-relative path, or returns "".
func recordPathProblem(value string) string {
	cleaned := path.Clean(value)
	switch {
	case strings.TrimSpace(value) == "":
		return "the path is empty"
	case strings.HasPrefix(value, "/") || strings.Contains(value, "\\") || filepath.IsAbs(value) ||
		filepath.VolumeName(value) != "" || strings.Contains(value, "://"):
		return "the path is not workspace-relative"
	case cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != value:
		return "the path climbs out of the project or is not clean"
	}
	return ""
}

// recordProbe reads the kind of a line.
type recordProbe struct {
	Kind string `json:"kind"`
}

// parseAppMapRecord reads a record: every line is one canonical entry, the
// header comes first, the entries follow in canonical order, and every
// reference resolves. It returns everything it found wrong at once.
//
// @implements req.appmap.0e9dc0c5225f
func parseAppMapRecord(content []byte) (*appMapRecord, []recordProblem) {
	record := &appMapRecord{kindLines: make(map[string][]int)}
	var problems []recordProblem
	text := string(content)
	hadNewline := strings.HasSuffix(text, "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	if len(lines) > 0 && !hadNewline {
		problems = append(problems, recordProblem{len(lines), "the file does not end with a line feed", true})
	}
	headers := 0
	for index, line := range lines {
		number := index + 1
		parsed, problem := record.readLine(number, line)
		if problem != nil {
			problems = append(problems, *problem)
			continue
		}
		if parsed.kind == recordHeaderKind {
			headers++
			if headers > 1 {
				problems = append(problems, recordProblem{number, "the record has more than one header entry", false})
			} else if number != 1 {
				problems = append(problems, recordProblem{number, "the header entry is not the first line", true})
			}
		}
		if parsed.canonical != line {
			problems = append(problems, recordProblem{number, "the line is not in canonical form", true})
		}
	}
	if headers == 0 {
		problems = append(problems, recordProblem{1, "the record has no header entry on its first line", false})
	} else if record.header.SchemaVersion != appMapRecordVersion {
		problems = append(problems, recordProblem{1, fmt.Sprintf("schemaVersion %d is not supported",
			record.header.SchemaVersion), false})
	}
	problems = append(problems, record.orderProblems()...)
	problems = append(problems, record.referenceProblems()...)
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Line < problems[j].Line })
	return record, problems
}

// readEntry is a decoded line: its kind and the canonical text of its entry.
type readEntry struct {
	kind      string
	canonical string
}

// readLine decodes one line into the record, or says what is wrong with it.
func (record *appMapRecord) readLine(number int, line string) (readEntry, *recordProblem) {
	var probe recordProbe
	if err := json.Unmarshal([]byte(line), &probe); err != nil {
		return readEntry{}, &recordProblem{number, "the line is not a JSON object with a kind", false}
	}
	var target any
	var sortKey string
	switch probe.Kind {
	case recordHeaderKind:
		target = &record.header
	case recordScreenKind:
		target = new(recordScreen)
	case recordStateKind:
		target = new(recordState)
	case recordEdgeKind:
		target = new(recordEdge)
	case recordFlowKind:
		target = new(recordFlow)
	case recordEntryKind:
		target = new(recordEntry)
	case recordCaptureKind:
		target = new(recordCapture)
	default:
		return readEntry{}, &recordProblem{number, fmt.Sprintf("unknown entry kind %q", probe.Kind), false}
	}
	if err := decodeStrict([]byte(line), target); err != nil {
		return readEntry{}, &recordProblem{number, fmt.Sprintf("a %s entry is invalid: %s", probe.Kind,
			jsonProblem(err)), false}
	}
	canonical, _ := json.Marshal(target)
	switch entry := target.(type) {
	case *recordScreen:
		record.screens, sortKey = append(record.screens, *entry), entry.ID
	case *recordState:
		record.states, sortKey = append(record.states, *entry), entry.Screen+"\x00"+entry.Key
	case *recordEdge:
		record.edges, sortKey = append(record.edges, *entry), edgeSortKey(*entry)
	case *recordFlow:
		record.flows, sortKey = append(record.flows, *entry), entry.ID
	case *recordEntry:
		record.entries, sortKey = append(record.entries, *entry), entry.App+"\x00"+entry.Screen
	case *recordCapture:
		record.captures, sortKey = append(record.captures, *entry), captureSortKey(*entry)
	}
	record.lines = append(record.lines, recordLine{
		rank: slices.Index(recordKinds, probe.Kind), key: sortKey, text: string(canonical), number: number,
	})
	record.kindLines[probe.Kind] = append(record.kindLines[probe.Kind], number)
	return readEntry{kind: probe.Kind, canonical: string(canonical)}, nil
}

// edgeSortKey orders and identifies an edge: source, target or exit, state,
// and action.
func edgeSortKey(edge recordEdge) string {
	return strings.Join([]string{edge.From, edge.To, edge.Exit, edge.State, edge.Action.Kind, edge.Action.Label},
		"\x00")
}

// captureSortKey orders and identifies a capture: screen, revision, variant,
// then its state and flow step.
func captureSortKey(capture recordCapture) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%09d", capture.Screen, capture.Revision, capture.Variant,
		capture.State, capture.Flow, capture.Step)
}

// orderProblems reports lines out of canonical order and repeated
// identities.
func (record *appMapRecord) orderProblems() []recordProblem {
	problems := make([]recordProblem, 0)
	seen := make(map[string]bool)
	var previous *recordLine
	for index := range record.lines {
		line := record.lines[index]
		identity := fmt.Sprintf("%d\x00%s", line.rank, line.key)
		switch {
		case line.rank == 0:
		case seen[identity]:
			problems = append(problems, recordProblem{
				line.number, "the entry repeats an identity of an earlier entry",
				false,
			})
		case previous != nil && (line.rank < previous.rank || line.rank == previous.rank && line.key < previous.key):
			problems = append(problems, recordProblem{line.number, "the entry is out of canonical order", true})
		}
		seen[identity] = true
		previous = &record.lines[index]
	}
	return problems
}

// recordIndex is what the references of a record resolve against: its
// screens, its states by screen, and its flows.
type recordIndex struct {
	screens map[string]recordScreen
	states  map[string]bool
	flows   map[string]recordFlow
}

func (record *appMapRecord) index() recordIndex {
	index := recordIndex{
		screens: make(map[string]recordScreen, len(record.screens)), states: make(map[string]bool, len(record.states)),
		flows: make(map[string]recordFlow, len(record.flows)),
	}
	for _, screen := range record.screens {
		index.screens[screen.ID] = screen
	}
	for _, state := range record.states {
		index.states[state.Screen+"\x00"+state.Key] = true
	}
	for _, flow := range record.flows {
		index.flows[flow.ID] = flow
	}
	return index
}

// referenceProblems reports entries that break the record's shape or name
// something that is not in it.
func (record *appMapRecord) referenceProblems() []recordProblem {
	lineOf := record.kindLines
	problems := make([]recordProblem, 0)
	// Each kind's entries are in file order, so the n-th entry of a kind sits
	// on the n-th line of that kind.
	add := func(kind string, index int, message string) {
		if message != "" {
			problems = append(problems, recordProblem{lineOf[kind][index], message, false})
		}
	}
	if len(lineOf[recordHeaderKind]) > 0 &&
		(strings.TrimSpace(record.header.Revision) == "" || strings.TrimSpace(record.header.Explorer) == "") {
		add(recordHeaderKind, 0, "the header must name the revision and the explorer")
	}
	index := record.index()
	for number, screen := range record.screens {
		add(recordScreenKind, number, recordScreenProblem(screen))
	}
	for number, state := range record.states {
		add(recordStateKind, number, recordStateProblem(state, index.screens))
	}
	for number, edge := range record.edges {
		add(recordEdgeKind, number, recordEdgeProblem(edge, index.screens, index.states))
	}
	for number, flow := range record.flows {
		add(recordFlowKind, number, recordFlowProblem(flow, index.screens, index.states))
	}
	for number, entry := range record.entries {
		add(recordEntryKind, number, recordEntryProblem(entry, index.screens))
	}
	for number, capture := range record.captures {
		add(recordCaptureKind, number, recordCaptureProblem(capture, index.screens, index.states, index.flows))
	}
	return problems
}

func recordEntryProblem(entry recordEntry, screens map[string]recordScreen) string {
	if !uiKeyPattern.MatchString(entry.App) {
		return fmt.Sprintf("app %q is not a valid app id", entry.App)
	}
	if _, found := screens[entry.Screen]; !found {
		return fmt.Sprintf("the entry names screen %s, which no screen entry defines", entry.Screen)
	}
	return ""
}

func recordScreenProblem(screen recordScreen) string {
	switch {
	case !uiKeyPattern.MatchString(screen.ID):
		return fmt.Sprintf("screen id %q must use lowercase letters, digits, and hyphens", screen.ID)
	case strings.TrimSpace(screen.Title) == "":
		return fmt.Sprintf("screen %s has no title", screen.ID)
	case screen.Source != nil:
		if problem := recordPathProblem(screen.Source.Path); problem != "" {
			return fmt.Sprintf("screen %s source: %s", screen.ID, problem)
		}
		if !uiDigestPattern.MatchString(screen.Source.Digest) {
			return fmt.Sprintf("screen %s source digest must be sha256:<64 lowercase hex>", screen.ID)
		}
	}
	return ""
}

func recordStateProblem(state recordState, screens map[string]recordScreen) string {
	switch {
	case !uiKeyPattern.MatchString(state.Key):
		return fmt.Sprintf("state key %q must use lowercase letters, digits, and hyphens", state.Key)
	case strings.TrimSpace(state.Title) == "":
		return fmt.Sprintf("state %s has no title", state.Key)
	case !slices.Contains(recordPresentations, state.Presentation):
		return fmt.Sprintf("state %s has the presentation %q, not one of %s", state.Key, state.Presentation,
			strings.Join(recordPresentations, ", "))
	}
	if _, found := screens[state.Screen]; !found {
		return fmt.Sprintf("state %s belongs to screen %s, which no screen entry defines", state.Key, state.Screen)
	}
	return ""
}

func recordEdgeProblem(edge recordEdge, screens map[string]recordScreen, states map[string]bool) string {
	switch {
	case !slices.Contains(recordActionKinds, edge.Action.Kind):
		return fmt.Sprintf("the edge action kind %q is not one of %s", edge.Action.Kind,
			strings.Join(recordActionKinds, ", "))
	case (edge.To == "") == (edge.Exit == ""):
		return "an edge names either a target screen in `to` or an `exit` label, not both or neither"
	}
	if _, found := screens[edge.From]; !found {
		return fmt.Sprintf("the edge starts at screen %s, which no screen entry defines", edge.From)
	}
	if _, found := screens[edge.To]; edge.To != "" && !found {
		return fmt.Sprintf("the edge goes to screen %s, which no screen entry defines", edge.To)
	}
	if edge.State != "" && !states[edge.From+"\x00"+edge.State] {
		return fmt.Sprintf("the edge starts in state %s, which screen %s does not have", edge.State, edge.From)
	}
	return ""
}

func recordFlowProblem(flow recordFlow, screens map[string]recordScreen, states map[string]bool) string {
	switch {
	case !uiKeyPattern.MatchString(flow.ID):
		return fmt.Sprintf("flow id %q must use lowercase letters, digits, and hyphens", flow.ID)
	case strings.TrimSpace(flow.Title) == "" || len(flow.Steps) == 0:
		return fmt.Sprintf("flow %s needs a title and at least one step", flow.ID)
	case flow.Category != "" && !uiKeyPattern.MatchString(flow.Category):
		return fmt.Sprintf("flow %s category %q must use lowercase letters, digits, and hyphens", flow.ID,
			flow.Category)
	}
	for number, step := range flow.Steps {
		if _, found := screens[step.Screen]; !found {
			return fmt.Sprintf("flow %s step %d names screen %s, which no screen entry defines", flow.ID, number+1,
				step.Screen)
		}
		if step.State != "" && !states[step.Screen+"\x00"+step.State] {
			return fmt.Sprintf("flow %s step %d names state %s, which screen %s does not have", flow.ID, number+1,
				step.State, step.Screen)
		}
	}
	if flow.Replay != nil {
		if problem := recordPathProblem(flow.Replay.File); problem != "" {
			return fmt.Sprintf("flow %s replay file: %s", flow.ID, problem)
		}
		if !uiDigestPattern.MatchString(flow.Replay.Digest) {
			return fmt.Sprintf("flow %s replay digest must be sha256:<64 lowercase hex>", flow.ID)
		}
	}
	return ""
}

func recordCaptureProblem(capture recordCapture, screens map[string]recordScreen, states map[string]bool,
	flows map[string]recordFlow,
) string {
	switch {
	case strings.TrimSpace(capture.Revision) == "" || !uiKeyPattern.MatchString(capture.Variant):
		return "a capture names its revision and a variant key of lowercase letters, digits, and hyphens"
	case !strings.HasPrefix(capture.Image.Ref, "artifacts/ui/") || recordPathProblem(capture.Image.Ref) != "":
		return "a capture image is a clean workspace-relative path under artifacts/ui/"
	case !uiDigestPattern.MatchString(capture.Image.Digest) || capture.Image.MediaType == "" ||
		capture.Image.Bytes <= 0:
		return "a capture image has a sha256 digest, a media type, and a size"
	}
	if _, found := screens[capture.Screen]; !found {
		return fmt.Sprintf("the capture names screen %s, which no screen entry defines", capture.Screen)
	}
	if capture.State != "" && !states[capture.Screen+"\x00"+capture.State] {
		return fmt.Sprintf("the capture names state %s, which screen %s does not have", capture.State, capture.Screen)
	}
	if capture.Flow == "" && capture.Step != 0 {
		return "a capture names a flow step only together with its flow"
	}
	if capture.Flow != "" {
		flow, found := flows[capture.Flow]
		if !found || capture.Step < 1 || capture.Step > len(flow.Steps) {
			return fmt.Sprintf("the capture names step %d of flow %s, which the record does not have", capture.Step,
				capture.Flow)
		}
	}
	return ""
}

// canonicalText is the record in canonical form and order.
func (record *appMapRecord) canonicalText() string {
	lines := slices.Clone(record.lines)
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].rank != lines[j].rank {
			return lines[i].rank < lines[j].rank
		}
		return lines[i].key < lines[j].key
	})
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.text)
		out.WriteByte('\n')
	}
	return out.String()
}

// recordProblemsText joins problems for a message.
func recordProblemsText(problems []recordProblem) string {
	parts := make([]string, 0, len(problems))
	for _, problem := range problems {
		parts = append(parts, problem.String())
	}
	return strings.Join(parts, "; ")
}

// fatalRecordProblems keeps the problems that normalizing cannot repair.
func fatalRecordProblems(problems []recordProblem) []recordProblem {
	return slices.DeleteFunc(slices.Clone(problems), func(problem recordProblem) bool { return problem.Fixable })
}

// recordLoad is a record found in the repository: whether it exists and
// whether it is valid. Target is the target a target record is for.
type recordLoad struct {
	target   string
	path     string
	state    string
	record   *appMapRecord
	problems []recordProblem
}

// The states of a record.
const (
	recordAbsent   = "absent"
	recordRecorded = "recorded"
	recordInvalid  = "invalid"
)

// targetProblem says how the header of a record breaks the rule of its file:
// `record.jsonl` names no target, and the record of a target names that
// target, which its file name already gives. A record without a header has
// the problem of having none.
//
// @implements req.appmap.cbc309bf78b8
func (record *appMapRecord) targetProblem(target string) (int, string) {
	lines := record.kindLines[recordHeaderKind]
	if len(lines) == 0 || record.header.Target == target {
		return 0, ""
	}
	if target == "" {
		return lines[0], fmt.Sprintf("the header names the target %s, which only record.<target>.jsonl may do",
			record.header.Target)
	}
	return lines[0], fmt.Sprintf("the header names %s, but the file is the record of the target %s",
		choose(record.header.Target == "", "no target", "the target "+record.header.Target), target)
}

// parseAppMapRecordFor reads a record and applies the rule of its target.
func parseAppMapRecordFor(content []byte, target string) (*appMapRecord, []recordProblem) {
	record, problems := parseAppMapRecord(content)
	if line, message := record.targetProblem(target); message != "" {
		problems = append(problems, recordProblem{line, message, false})
		sort.SliceStable(problems, func(i, j int) bool { return problems[i].Line < problems[j].Line })
	}
	return record, problems
}

// loadTargetRecords reads every target record in a folder, by target. The
// folder is a path relative to the project root.
func loadTargetRecords(files repoFiles, root, folder string) map[string]recordLoad {
	loads := make(map[string]recordLoad)
	names, _ := files.children(filepath.Join(root, filepath.FromSlash(folder)))
	for _, name := range names {
		if target, isRecord := targetOfRecordName(name); isRecord {
			loads[target] = loadAppMapRecord(files, root, folder+"/"+name, target)
		}
	}
	return loads
}

// loadAppMapRecord reads the record at a path. A record with any problem is
// invalid and contributes nothing to the map. The target is the one the
// record is for, or empty for `record.jsonl`.
func loadAppMapRecord(files repoFiles, root, relative, target string) recordLoad {
	load := recordLoad{path: relative, state: recordAbsent, target: target}
	content, err := files.readFile(filepath.Join(root, filepath.FromSlash(relative)))
	if errors.Is(err, os.ErrNotExist) {
		return load
	}
	if err != nil {
		load.state, load.problems = recordInvalid, []recordProblem{{
			1, "the record cannot be read: " + err.Error(),
			false,
		}}
		return load
	}
	load.record, load.problems = parseAppMapRecordFor(content, target)
	load.state = choose(len(load.problems) == 0, recordRecorded, recordInvalid)
	return load
}

// usable is the record's content when it is valid, else nil.
func (load recordLoad) usable() *appMapRecord {
	if load.state == recordRecorded {
		return load.record
	}
	return nil
}

// recordChanged tells which lines of a record's original text differ from the
// canonical text, by position.
func recordChanged(original, canonical string) int {
	before, after := strings.Split(strings.TrimSuffix(original, "\n"), "\n"),
		strings.Split(strings.TrimSuffix(canonical, "\n"), "\n")
	changed := 0
	for index := range after {
		if index >= len(before) || before[index] != after[index] {
			changed++
		}
	}
	return changed
}

// normalizeAppMapRecord rewrites a valid record into canonical form and
// order and says how many lines changed; a canonical record stays
// byte-identical.
//
// @implements req.appmap.0e9dc0c5225f
func normalizeAppMapRecord(root, relative, target string) (changed int, problems []recordProblem, err error) {
	absolute := filepath.Join(root, filepath.FromSlash(relative))
	content, err := os.ReadFile(absolute)
	if err != nil {
		return 0, nil, err
	}
	record, found := parseAppMapRecordFor(content, target)
	if fatal := fatalRecordProblems(found); len(fatal) > 0 {
		return 0, fatal, nil
	}
	canonical := record.canonicalText()
	if canonical == string(content) {
		return 0, nil, nil
	}
	changed = recordChanged(string(content), canonical)
	return changed, nil, writeFileAtomic(absolute, bytes.NewBufferString(canonical).Bytes())
}
