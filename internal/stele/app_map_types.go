package stele

// The statuses of a screen.
const (
	appMapSpecified   = "specified"
	appMapPlanned     = "planned"
	appMapUnspecified = "unspecified"
)

// The most apps, screens, flows, components, gaps, edges, and change overlays
// a map lists. The totals always report every one.
const (
	appMapMaxApps       = 100
	appMapMaxScreens    = 2000
	appMapMaxFlows      = 500
	appMapMaxComponents = 2000
	appMapMaxGaps       = 500
	appMapMaxEdges      = 5000
	appMapMaxOverlays   = 100
)

const appMapSchemaVersion = 1

// appMapSpecsScope is the project scope of the current specifications.
var appMapSpecsScope = ReviewScope{Kind: "specs", ID: "specs"}

// ProjectAppMapV1 is the canonical, transport-neutral map of a whole
// project's apps: the apps and the shared domain, their flows, screens,
// edges, and navigation skeletons, the components, the element inventory,
// the overlays of active changes, the gaps, and the state of the recorded map
// and of the optional design catalog. A renderer draws it without joining or
// classifying anything itself.
//
// @implements req.appmap.44692cfaeee9
type ProjectAppMapV1 struct {
	SchemaVersion int               `json:"schemaVersion"`
	Project       ProjectIdentity   `json:"project"`
	Revision      string            `json:"revision,omitempty"`
	Repository    ReviewRepository  `json:"repository"`
	Digest        string            `json:"digest"`
	Counts        AppMapCounts      `json:"counts"`
	Totals        AppMapTotals      `json:"totals"`
	Record        AppMapRecordState `json:"record"`
	Catalog       AppMapCatalog     `json:"catalog"`
	Apps          []AppMapApp       `json:"apps"`
	Shared        []AppMapShared    `json:"shared"`
	Flows         []AppMapFlow      `json:"flows"`
	Screens       []AppMapScreen    `json:"screens"`
	Edges         []AppMapEdge      `json:"edges"`
	Skeletons     []AppMapSkeleton  `json:"skeletons"`
	Components    []AppMapComponent `json:"components"`
	Elements      []AppMapElement   `json:"elements"`
	Overlays      []AppMapOverlay   `json:"overlays"`
	Gaps          []AppMapGap       `json:"gaps"`
}

// AppMapElementCounts sums the known element counts of the map's screens,
// in total and by element type, with the number of screens that have one.
type AppMapElementCounts struct {
	Total   int            `json:"total"`
	ByType  map[string]int `json:"byType"`
	Screens int            `json:"screens"`
}

// AppMapAppCounts are the numbers of one app: its screens by status, its
// flows, and its element counts.
type AppMapAppCounts struct {
	Screens     int                 `json:"screens"`
	Specified   int                 `json:"specified"`
	Planned     int                 `json:"planned"`
	Unspecified int                 `json:"unspecified"`
	Flows       int                 `json:"flows"`
	Elements    AppMapElementCounts `json:"elements"`
}

// AppMapCounts are the map's numbers: apps, screens by status and in total,
// flows, components, and element counts.
type AppMapCounts struct {
	Apps       int `json:"apps"`
	Components int `json:"components"`
	AppMapAppCounts
}

// AppMapTotals are the complete sizes of the listed collections, which the
// bounds may cut short, and the gaps by kind.
type AppMapTotals struct {
	Apps       int            `json:"apps"`
	Screens    int            `json:"screens"`
	Flows      int            `json:"flows"`
	Components int            `json:"components"`
	Edges      int            `json:"edges"`
	Overlays   int            `json:"overlays"`
	Gaps       int            `json:"gaps"`
	GapsByKind map[string]int `json:"gapsByKind"`
}

// AppMapRecordState is the state of the current record: absent, recorded, or
// invalid, with its revision, explorer, and counts when it is recorded, and
// the first problem when it is invalid.
type AppMapRecordState struct {
	Target   string `json:"target,omitempty"`
	State    string `json:"state"`
	Revision string `json:"revision,omitempty"`
	Explorer string `json:"explorer,omitempty"`
	Screens  int    `json:"screens"`
	States   int    `json:"states"`
	Edges    int    `json:"edges"`
	Flows    int    `json:"flows"`
	Entries  int    `json:"entries"`
	Captures int    `json:"captures"`
	Problem  string `json:"problem,omitempty"`
	// Targets is the state of the record of each target of the project's
	// apps, in the order the apps list them.
	Targets []AppMapRecordState `json:"targets,omitempty"`
}

// AppMapCatalog is the state of the design catalog: absent, or stored with
// the catalog's provider, revision, and number of screens. Refresh is the
// outcome of the last refresh whenever one was recorded.
type AppMapCatalog struct {
	State           string                  `json:"state"`
	Provider        string                  `json:"provider,omitempty"`
	ProviderVersion string                  `json:"providerVersion,omitempty"`
	Revision        string                  `json:"revision,omitempty"`
	Screens         int                     `json:"screens"`
	Refresh         *UiCatalogRefreshRecord `json:"refresh,omitempty"`
}

// AppMapAppChange is an active change with a delta specification at or below
// an app's path, with its lifecycle stage.
type AppMapAppChange struct {
	Change string `json:"change"`
	Stage  string `json:"stage"`
}

// AppMapArea is a functional area of an app: the capability path of the
// behavior its screens and flows link, the purpose of that capability when it
// is a current specification, and its numbers of screens and flows.
type AppMapArea struct {
	Path    string `json:"path"`
	Purpose string `json:"purpose,omitempty"`
	Screens int    `json:"screens"`
	Flows   int    `json:"flows"`
}

// AppMapApp is one app: a capability folder of the specifications. A
// proposed app is an unapproved plan entry; it takes effect nowhere and
// counts in no total.
type AppMapApp struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Path       string            `json:"path"`
	Source     string            `json:"source"`
	Purpose    string            `json:"purpose,omitempty"`
	Planned    bool              `json:"planned"`
	Proposed   bool              `json:"proposed,omitempty"`
	ProposedBy string            `json:"proposedBy,omitempty"`
	FrontEnd   bool              `json:"frontEnd"`
	Changes    []AppMapAppChange `json:"changes"`
	Counts     AppMapAppCounts   `json:"counts"`
	Areas      []AppMapArea      `json:"areas"`
	// Targets are the targets of an app that has some, in declared order.
	Targets []AppMapAppTarget `json:"targets,omitempty"`
}

// The sources that name a target of an app.
const (
	targetSourceSpecifications = "specifications"
	targetSourceConfiguration  = "configuration"
	targetSourceBoth           = "both"
)

// AppMapAppTarget is one target of an app: which of the specifications and
// the configuration name it, the state of its record, and the numbers of the
// app's screens, flows, and edges on it.
type AppMapAppTarget struct {
	Name    string            `json:"name"`
	Source  string            `json:"source"`
	Record  AppMapRecordState `json:"record"`
	Screens int               `json:"screens"`
	Flows   int               `json:"flows"`
	Edges   int               `json:"edges"`
}

// The extents of a spread.
const (
	extentAll  = "all"
	extentSome = "some"
	extentOne  = "one"
)

// AppMapSpread is where something exists among the targets of its app: the
// targets, in the app's order, and whether that is every target, one, or some.
type AppMapSpread struct {
	Targets []string `json:"targets"`
	Extent  string   `json:"extent"`
}

// AppMapShared is a capability folder that lies in no app, with the apps that
// use it.
type AppMapShared struct {
	Path    string   `json:"path"`
	Purpose string   `json:"purpose,omitempty"`
	UsedBy  []string `json:"usedBy"`
}

// AppMapBehavior is a linked requirement or scenario, with the project scope
// it is resolved in and the capability it belongs to.
type AppMapBehavior struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Capability string      `json:"capability,omitempty"`
	Scope      ReviewScope `json:"scope"`
}

// AppMapOccurrence is one presentation of a screen: a member of a UI scope's
// current inventory (or an approved member the inventory lacks), with the
// scope's mapping approval and the member's change against the approved
// inventory. Change is empty for an unchanged member.
type AppMapOccurrence struct {
	Scope      ReviewScope `json:"scope"`
	UiScope    string      `json:"uiScope"`
	UiKind     string      `json:"uiKind"`
	Member     string      `json:"member"`
	MemberKind string      `json:"memberKind"`
	Order      int         `json:"order,omitempty"`
	State      string      `json:"state,omitempty"`
	Approval   string      `json:"approval"`
	Change     string      `json:"change,omitempty"`
}

// AppMapTouchingChange is an active change with an occurrence of a screen:
// its lifecycle stage and the occurrence's member change, or unchanged.
type AppMapTouchingChange struct {
	Change       string `json:"change"`
	Stage        string `json:"stage"`
	MemberChange string `json:"memberChange"`
}

// AppMapVariant is a variant of a screen with its environment.
type AppMapVariant struct {
	Key         string        `json:"key"`
	Environment UiEnvironment `json:"environment"`
}

// AppMapMedia is a media reference with the project scope that references
// it, absent for a catalog thumbnail or a recorded capture, which no project
// scope owns.
type AppMapMedia struct {
	UiMediaRef
	Scope *ReviewScope `json:"scope,omitempty"`
}

// AppMapDesignRef is the design reference of a catalog screen.
type AppMapDesignRef struct {
	Locator  string `json:"locator"`
	Selector string `json:"selector,omitempty"`
	Digest   string `json:"digest"`
}

// AppMapDesign summarizes the design coverage cells of a screen's or
// component's occurrences by state, names its thumbnail, and for an
// unspecified screen carries the catalog's design reference.
type AppMapDesign struct {
	Cells     UiCoverageCounts `json:"cells"`
	Thumbnail *AppMapMedia     `json:"thumbnail,omitempty"`
	Reference *AppMapDesignRef `json:"reference,omitempty"`
}

// AppMapCaptureImage is the latest image of a screen: the actual image of
// its primary occurrence's first render capture with one, else the expected
// image, with the capture and its state.
type AppMapCaptureImage struct {
	Role    string      `json:"role"`
	Capture string      `json:"capture"`
	Variant string      `json:"variant"`
	State   string      `json:"state"`
	Media   AppMapMedia `json:"media"`
}

// AppMapCapture is the aggregate state of a screen's required captures in
// approved scopes (or none) and its latest image.
type AppMapCapture struct {
	State string              `json:"state"`
	Image *AppMapCaptureImage `json:"image,omitempty"`
}

// AppMapElements are the declared element counts of a screen and their total.
type AppMapElements struct {
	Total  int            `json:"total"`
	ByType map[string]int `json:"byType"`
}

// AppMapSource is the code file a recorded screen lives in.
type AppMapSource struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// AppMapState is a recorded state of a screen: a modal, a sheet, a drawer, a
// popover, or an inline state.
type AppMapState struct {
	Key          string `json:"key"`
	Title        string `json:"title"`
	Presentation string `json:"presentation"`
}

// AppMapRecordedCapture is a capture of the record, per revision.
type AppMapRecordedCapture struct {
	Revision string      `json:"revision"`
	Variant  string      `json:"variant"`
	State    string      `json:"state,omitempty"`
	Flow     string      `json:"flow,omitempty"`
	Step     int         `json:"step,omitempty"`
	Image    AppMapMedia `json:"image"`
	// Record is the record the capture comes from: the current record or the
	// record of a change.
	Record ReviewScope `json:"record"`
}

// AppMapScreenFlow is a flow in which a screen is a step, with the screen's
// step order in it.
type AppMapScreenFlow struct {
	Flow   string      `json:"flow"`
	Scope  ReviewScope `json:"scope"`
	Order  int         `json:"order"`
	Target string      `json:"target,omitempty"`
}

// AppMapScreen is one screen of the map.
type AppMapScreen struct {
	Key              string                  `json:"key"`
	Title            string                  `json:"title"`
	App              string                  `json:"app,omitempty"`
	Area             string                  `json:"area,omitempty"`
	Group            string                  `json:"group,omitempty"`
	Route            string                  `json:"route,omitempty"`
	Source           *AppMapSource           `json:"source,omitempty"`
	Recorded         bool                    `json:"recorded"`
	States           []AppMapState           `json:"states"`
	Status           string                  `json:"status"`
	Behavior         []AppMapBehavior        `json:"behavior"`
	Occurrences      []AppMapOccurrence      `json:"occurrences"`
	Flows            []AppMapScreenFlow      `json:"flows"`
	LeadsTo          []string                `json:"leadsTo"`
	ReachedFrom      []string                `json:"reachedFrom"`
	Changes          []AppMapTouchingChange  `json:"changes"`
	Variants         []AppMapVariant         `json:"variants"`
	Design           AppMapDesign            `json:"design"`
	Capture          AppMapCapture           `json:"capture"`
	RecordedCaptures []AppMapRecordedCapture `json:"recordedCaptures"`
	Presence         string                  `json:"presence"`
	Elements         *AppMapElements         `json:"elements,omitempty"`
	// Targets are the sides of a screen of an app that has targets, one per
	// target that specifies or records the screen, in the app's order.
	Targets []AppMapScreenSide `json:"targets,omitempty"`
	// Spread says on which targets the screen exists, and Comparison names
	// the aspects in which its sides differ when it exists on two or more.
	Spread     *AppMapSpread `json:"spread,omitempty"`
	Comparison []string      `json:"comparison,omitempty"`
}

// The aspects in which the sides of a screen may differ, in order.
const (
	aspectTitle       = "title"
	aspectStates      = "states"
	aspectLeadsTo     = "leadsTo"
	aspectReachedFrom = "reachedFrom"
	aspectElements    = "elements"
)

var appMapAspects = []string{aspectTitle, aspectStates, aspectLeadsTo, aspectReachedFrom, aspectElements}

// AppMapScreenSide is one target's side of a screen: whether the
// specifications place the screen on the target and whether the target's
// record has it, what that record says, and what the target's occurrence
// says about its design, capture, and elements.
type AppMapScreenSide struct {
	Target           string                  `json:"target"`
	Specified        bool                    `json:"specified"`
	Recorded         bool                    `json:"recorded"`
	Title            string                  `json:"title"`
	Route            string                  `json:"route,omitempty"`
	Source           *AppMapSource           `json:"source,omitempty"`
	States           []AppMapState           `json:"states"`
	LeadsTo          []string                `json:"leadsTo"`
	ReachedFrom      []string                `json:"reachedFrom"`
	RecordedCaptures []AppMapRecordedCapture `json:"recordedCaptures"`
	Design           *AppMapDesign           `json:"design,omitempty"`
	Capture          *AppMapCapture          `json:"capture,omitempty"`
	Elements         *AppMapElements         `json:"elements,omitempty"`
}

// AppMapStep is one step of a flow: a checkpoint of a flow scope's current
// inventory or a step of a recorded flow, with its screen's status and the
// number of requirements and scenarios the screen links. Change is empty for
// an unchanged checkpoint, and ApprovedOrder names the position a moved
// checkpoint had.
type AppMapStep struct {
	Order         int    `json:"order"`
	Member        string `json:"member,omitempty"`
	Title         string `json:"title"`
	Screen        string `json:"screen"`
	State         string `json:"state,omitempty"`
	Status        string `json:"status"`
	Linked        int    `json:"linked"`
	Change        string `json:"change,omitempty"`
	ApprovedOrder int    `json:"approvedOrder,omitempty"`
}

// AppMapRemovedStep is an approved checkpoint the current inventory lacks.
type AppMapRemovedStep struct {
	Order  int    `json:"order"`
	Member string `json:"member"`
	Title  string `json:"title"`
	Screen string `json:"screen"`
}

// AppMapRecording is a flow scope's recording capture for one variant.
type AppMapRecording struct {
	Variant string       `json:"variant"`
	Capture string       `json:"capture"`
	State   string       `json:"state"`
	Media   *AppMapMedia `json:"media,omitempty"`
}

// AppMapReplay is the latest stored replay of a recorded flow: matched,
// drift naming the first step that differs, or unavailable.
type AppMapReplay struct {
	Outcome  string `json:"outcome"`
	Revision string `json:"revision,omitempty"`
	Step     int    `json:"step,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// The origins and journey states of a flow.
const (
	flowOriginScope  = "scope"
	flowOriginRecord = "record"
	journeyKey       = "key"
	journeyProposed  = "proposed"
	journeyRecorded  = "recorded"
)

// AppMapFlow is one flow: a flow scope of a UI plan, or a flow of a record,
// as an ordered path of screens. Unavailable says why a flow scope without a
// current inventory has no steps. Crosses lists the other apps whose screens
// the flow walks.
type AppMapFlow struct {
	ID          string              `json:"id"`
	Origin      string              `json:"origin"`
	UiScope     string              `json:"uiScope,omitempty"`
	Scope       ReviewScope         `json:"scope"`
	App         string              `json:"app,omitempty"`
	Crosses     []string            `json:"crosses"`
	Title       string              `json:"title"`
	Area        string              `json:"area,omitempty"`
	Behavior    []AppMapBehavior    `json:"behavior"`
	Approval    string              `json:"approval,omitempty"`
	Verdict     string              `json:"verdict,omitempty"`
	Journey     string              `json:"journey,omitempty"`
	Category    string              `json:"category,omitempty"`
	Unavailable string              `json:"unavailable,omitempty"`
	Start       string              `json:"start,omitempty"`
	End         string              `json:"end,omitempty"`
	StepCount   int                 `json:"stepCount"`
	Steps       []AppMapStep        `json:"steps"`
	Removed     []AppMapRemovedStep `json:"removed"`
	Recordings  []AppMapRecording   `json:"recordings"`
	Replayable  bool                `json:"replayable,omitempty"`
	Replay      *AppMapReplay       `json:"replay,omitempty"`
	// Target is the target of a flow of an app that has targets, and
	// Siblings and Spread say where the same journey exists on the others.
	Target   string              `json:"target,omitempty"`
	Siblings []AppMapFlowSibling `json:"siblings,omitempty"`
	Spread   *AppMapSpread       `json:"spread,omitempty"`
}

// AppMapFlowSibling names a flow of the same journey on another target.
type AppMapFlowSibling struct {
	Flow   string      `json:"flow"`
	Scope  ReviewScope `json:"scope"`
	Target string      `json:"target"`
}

// AppMapAction is the action that triggers an edge.
type AppMapAction struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

// AppMapEdge is an edge of the recorded map: from a screen to a screen, or
// from a screen to an exit that leaves the app, with the action that
// triggers it and the flows that walk it.
type AppMapEdge struct {
	Key      string       `json:"key"`
	From     string       `json:"from"`
	To       string       `json:"to,omitempty"`
	Exit     string       `json:"exit,omitempty"`
	State    string       `json:"state,omitempty"`
	Action   AppMapAction `json:"action"`
	App      string       `json:"app,omitempty"`
	CrossApp bool         `json:"crossApp,omitempty"`
	Flows    []string     `json:"flows"`
	Target   string       `json:"target,omitempty"`
}

// The roles of an edge of a skeleton.
const (
	edgeRoleTree    = "tree"
	edgeRoleForward = "forward"
	edgeRoleLateral = "lateral"
	edgeRoleBack    = "back"
)

// AppMapEntry is an entry screen of an app: where a person enters it,
// recorded by an explorer, approved by a person, or proposed.
type AppMapEntry struct {
	Screen string `json:"screen"`
	Source string `json:"source"`
}

// AppMapExit is a way out of an app from a screen: the label of what the
// action leaves the app for, or an edge into another app.
type AppMapExit struct {
	Edge  string `json:"edge"`
	Label string `json:"label"`
	App   string `json:"app,omitempty"`
	To    string `json:"to,omitempty"`
}

// AppMapSkeletonScreen is a screen of an app's skeleton: its depth from the
// nearest entry and its parent, none when no entry reaches it. Mark is only
// set in the skeleton of an overlay.
type AppMapSkeletonScreen struct {
	Key         string       `json:"key"`
	Depth       *int         `json:"depth,omitempty"`
	Parent      string       `json:"parent,omitempty"`
	Unreachable bool         `json:"unreachable,omitempty"`
	Exits       []AppMapExit `json:"exits"`
	Mark        string       `json:"mark,omitempty"`
}

// AppMapSkeletonEdge is an edge between two screens of an app, with its role
// and the action that triggers it, so a renderer labels it with no join. Mark
// is only set in the skeleton of an overlay, where a removed edge has no role.
type AppMapSkeletonEdge struct {
	Key    string       `json:"key"`
	From   string       `json:"from"`
	To     string       `json:"to"`
	Role   string       `json:"role,omitempty"`
	Action AppMapAction `json:"action"`
	Mark   string       `json:"mark,omitempty"`
}

// AppMapJourney is a flow of an app prepared for highlighting: its category,
// start and end screens, the label of its first action, its number of
// screens, and the keys of the edges it walks in order.
type AppMapJourney struct {
	Flow     string      `json:"flow"`
	Scope    ReviewScope `json:"scope"`
	Title    string      `json:"title"`
	Category string      `json:"category,omitempty"`
	Start    string      `json:"start,omitempty"`
	End      string      `json:"end,omitempty"`
	Via      string      `json:"via,omitempty"`
	Screens  int         `json:"screens"`
	Edges    []string    `json:"edges"`
	// Spread is where the journey exists among the targets of its app.
	Spread *AppMapSpread `json:"spread,omitempty"`
}

// AppMapSkeleton is everything a renderer needs to draw one app as a site
// map: its entries, the depth and parent of each screen, each edge's role,
// the exits, and the journeys. It carries no coordinate, size, or position.
type AppMapSkeleton struct {
	App           string                 `json:"app"`
	Target        string                 `json:"target,omitempty"`
	Entries       []AppMapEntry          `json:"entries"`
	EntryInferred bool                   `json:"entryInferred,omitempty"`
	Screens       []AppMapSkeletonScreen `json:"screens"`
	Edges         []AppMapSkeletonEdge   `json:"edges"`
	Unreachable   []string               `json:"unreachable"`
	Journeys      []AppMapJourney        `json:"journeys"`
}

// AppMapComponent is a member of a component-set scope, listed apart from
// the screens.
type AppMapComponent struct {
	Scope   ReviewScope  `json:"scope"`
	UiScope string       `json:"uiScope"`
	Key     string       `json:"key"`
	Kind    string       `json:"kind"`
	Title   string       `json:"title"`
	State   string       `json:"state,omitempty"`
	Design  AppMapDesign `json:"design"`
}

// AppMapElementApp is the number of an element type in one app.
type AppMapElementApp struct {
	App     string `json:"app"`
	Total   int    `json:"total"`
	Screens int    `json:"screens"`
}

// AppMapElement is an element type of the inventory: its total, the number of
// screens that declare it, and the same two numbers per app.
type AppMapElement struct {
	Type    string             `json:"type"`
	Total   int                `json:"total"`
	Screens int                `json:"screens"`
	Apps    []AppMapElementApp `json:"apps"`
}

// The kinds of gap, in canonical order.
const (
	gapUnspecifiedScreen = "unspecified-screen"
	gapInventoryMissing  = "inventory-missing"
	gapDesignMissing     = "design-missing"
	gapCaptureMissing    = "capture-missing"
	gapUnrecordedRoute   = "unrecorded-route"
	gapUnrecordedScreen  = "unrecorded-screen"
	// The kinds of an app that has targets.
	gapUnrecordedTarget     = "unrecorded-target"
	gapUnrecordedJourney    = "unrecorded-journey"
	gapRecordedNotSpecified = "recorded-not-specified"
)

var appMapGapKinds = []string{
	gapUnspecifiedScreen, gapInventoryMissing, gapDesignMissing, gapCaptureMissing, gapUnrecordedRoute,
	gapUnrecordedScreen, gapUnrecordedTarget, gapUnrecordedJourney, gapRecordedNotSpecified,
}

// appMapTargetGapKinds are the kinds that only a map with targets reports.
var appMapTargetGapKinds = []string{gapUnrecordedTarget, gapUnrecordedJourney, gapRecordedNotSpecified}

// AppMapGap is an informational gap: it never changes a finding, a verdict,
// or an exit code. Scope is absent for a designed screen no scope presents.
type AppMapGap struct {
	Kind   string          `json:"kind"`
	Scope  *ReviewScope    `json:"scope,omitempty"`
	App    string          `json:"app,omitempty"`
	Target string          `json:"target"`
	Link   *AppMapBehavior `json:"link,omitempty"`
	Reason string          `json:"reason"`
	// ForTarget is the target a gap of an app that has targets concerns; the
	// gap's own Target is its subject.
	ForTarget string `json:"forTarget,omitempty"`
	// area is the capability path the gap's app is derived from.
	area string
}
