package stele

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
)

const uiInventoryVersion = 1

// uiMemberKinds are the member kinds each scope kind's inventory may hold.
var uiMemberKinds = map[string][]string{
	"flow":          {"checkpoint"},
	"surface-set":   {"screen", "state"},
	"component-set": {"component", "story", "state"},
}

// UiReference is a contained design or implementation reference of an
// inventory member, with the digest of its bytes.
type UiReference struct {
	Ref    string `json:"ref"`
	Digest string `json:"digest"`
}

// UiDesignCell is a member's design declaration for one variant: a design
// reference with its digest and an optional display-only thumbnail, or the
// reason the variant needs no dedicated design.
type UiDesignCell struct {
	Locator       string      `json:"locator,omitempty"`
	Selector      string      `json:"selector,omitempty"`
	Digest        string      `json:"digest,omitempty"`
	Thumbnail     *UiMediaRef `json:"thumbnail,omitempty"`
	NotApplicable string      `json:"notApplicable,omitempty"`
}

// UiInventoryMember is one detailed member of a scope: a flow checkpoint, a
// screen or state, or a component, story, or component state. Variants maps
// each applicable variant to its capture kinds, and Designs each listed
// variant to its design declaration. Screen is the optional project-wide key
// of the screen a checkpoint, screen, or state shows.
type UiInventoryMember struct {
	Key            string                  `json:"key"`
	Kind           string                  `json:"kind"`
	Order          int                     `json:"order,omitempty"`
	Title          string                  `json:"title"`
	SourceDigest   string                  `json:"sourceDigest"`
	State          string                  `json:"state,omitempty"`
	Screen         string                  `json:"screen,omitempty"`
	Design         *UiReference            `json:"design,omitempty"`
	Implementation *UiReference            `json:"implementation,omitempty"`
	Variants       map[string][]string     `json:"variants"`
	Designs        map[string]UiDesignCell `json:"designs,omitempty"`
	// Elements counts the design elements of the member by type. It is
	// display-only: outside the inventory digest and the member comparison.
	Elements map[string]int `json:"elements,omitempty"`
}

// UiAdapterInventoryV1 is the detailed inventory an adapter discovers for
// one scope. Revision is opaque provider metadata such as an ETag; Stele
// computes Digest over the canonical members and ignores a supplied one.
type UiAdapterInventoryV1 struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	Scope           string              `json:"scope"`
	Provider        string              `json:"provider"`
	ProviderVersion string              `json:"providerVersion"`
	Revision        string              `json:"revision,omitempty"`
	Members         []UiInventoryMember `json:"members"`
	Digest          string              `json:"digest,omitempty"`
}

// UiInventoryDelta classifies the member changes of a current inventory
// against the approved snapshot, by member key.
type UiInventoryDelta struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Moved   []string `json:"moved"`
	Changed []string `json:"changed"`
}

// empty tells whether the delta has no change.
func (delta UiInventoryDelta) empty() bool {
	return len(delta.Added)+len(delta.Removed)+len(delta.Moved)+len(delta.Changed) == 0
}

// summary describes the delta for a finding, or returns "".
func (delta UiInventoryDelta) summary() string {
	parts := make([]string, 0, 4)
	for _, group := range []struct {
		name string
		keys []string
	}{{"added", delta.Added}, {"removed", delta.Removed}, {"moved", delta.Moved}, {"changed", delta.Changed}} {
		if len(group.keys) > 0 {
			parts = append(parts, group.name+" "+strings.Join(group.keys, ", "))
		}
	}
	return strings.Join(parts, "; ")
}

// parseUIInventory strictly decodes an inventory for a scope and validates
// its structure. It returns the canonical inventory with its computed
// digest, or the problem.
//
// @implements req.uiverification.e6c41d679531
func parseUIInventory(content []byte, scope UiScope) (UiAdapterInventoryV1, string) {
	var inventory UiAdapterInventoryV1
	if err := decodeStrict(content, &inventory); err != nil {
		return inventory, jsonProblem(err)
	}
	if problem := uiInventoryProblem(inventory, scope); problem != "" {
		return inventory, problem
	}
	return canonicalInventory(inventory), ""
}

// inventoryReferenceProblem checks the references of a discovered inventory:
// each member reference and file design is contained and its bytes match its
// digest, a remote design follows the scope provider's allowlist, and each
// thumbnail is valid media under artifacts/ui/. An unsafe design locator or
// thumbnail is named UI_REFERENCE_UNSAFE. Stored inventories are not checked
// again, since the files may change later.
//
// @implements req.designcoverage.0b41bc7979f5
func inventoryReferenceProblem(root string, config *UiConfig, scope UiScope, inventory UiAdapterInventoryV1) string {
	for _, member := range inventory.Members {
		for _, reference := range []struct {
			name  string
			value *UiReference
		}{{"design", member.Design}, {"implementation", member.Implementation}} {
			if problem := uiMemberReferenceProblem(root, reference.value); problem != "" {
				return fmt.Sprintf("member %s: %s %s", member.Key, reference.name, problem)
			}
		}
		for _, variant := range sortedKeys(member.Designs) {
			problem := designCellReferenceProblem(root, config, scope, variant, member.Designs[variant])
			if problem != "" {
				return strings.Replace(problem, "{member}", "member "+member.Key, 1)
			}
		}
	}
	return ""
}

// designCellReferenceProblem checks one design declaration's locator and
// thumbnail. The returned problem names the member as {member}.
func designCellReferenceProblem(root string, config *UiConfig, scope UiScope, variant string,
	cell UiDesignCell,
) string {
	return designReferenceProblem(root, config, scope.Design.Provider, "designs."+variant, cell)
}

// designReferenceProblem checks a design declaration's locator, by the rules
// of its provider, and its thumbnail. The returned problem names the member
// as {member}, and the declaration as field.
func designReferenceProblem(root string, config *UiConfig, provider, field string, cell UiDesignCell) string {
	unsafe := func(name, reference, problem string) string {
		return fmt.Sprintf("UI_REFERENCE_UNSAFE: {member}: %s.%s %s is unsafe: %s", field, name, reference, problem)
	}
	if cell.Thumbnail != nil && cell.Thumbnail.Remote != nil {
		// Stele writes remote into the inventory it stored; an adapter never does.
		return fmt.Sprintf("{member}: %s.thumbnail carries remote, which only Stele writes", field)
	}
	if cell.Locator != "" {
		if provider == uiFileProvider {
			content, problem, err := readContained(root, cell.Locator, config.limits().ImageBytes)
			switch {
			case problem != "":
				return unsafe("locator", cell.Locator, problem)
			case err != nil:
				return fmt.Sprintf("{member}: %s.locator %s cannot be read", field, cell.Locator)
			case uiContentDigest(content) != cell.Digest:
				return fmt.Sprintf("{member}: %s.locator %s does not match its digest", field, cell.Locator)
			}
		} else if problem, redacted := remoteLocatorProblem(config, provider,
			cell.Locator); problem != "" {
			return unsafe("locator", redacted, problem)
		}
	}
	thumbnail := cell.Thumbnail
	if thumbnail == nil {
		return ""
	}
	if cleaned := path.Clean(thumbnail.Ref); strings.HasPrefix(thumbnail.Ref, "/") ||
		!strings.HasPrefix(cleaned, uiArtifactsDir+"/") {
		return unsafe("thumbnail", thumbnail.Ref, "a thumbnail must lie under "+uiArtifactsDir+"/")
	}
	if problem := mediaMetadataProblem("thumbnail", *thumbnail, config.limits()); problem != "" {
		return fmt.Sprintf("{member}: %s.thumbnail %s is invalid: %s", field, thumbnail.Ref, problem)
	}
	if code, message := mediaContentFinding(root, "thumbnail", *thumbnail); code != "" {
		return fmt.Sprintf("%s: {member}: %s.%s", code, field, message)
	}
	return ""
}

// uiInventoryProblem explains why an inventory breaks the contract for its
// scope, or returns "".
func uiInventoryProblem(inventory UiAdapterInventoryV1, scope UiScope) string {
	switch {
	case inventory.SchemaVersion != uiInventoryVersion:
		return fmt.Sprintf("schemaVersion %d is not supported", inventory.SchemaVersion)
	case inventory.Scope != scope.ID:
		return fmt.Sprintf("the inventory is for scope %q, not %s", inventory.Scope, scope.ID)
	case inventory.Provider != scope.Design.Provider:
		return fmt.Sprintf("provider %q differs from the planned provider %q", inventory.Provider,
			scope.Design.Provider)
	case len(inventory.Members) == 0:
		return "the inventory has no members"
	}
	seen := make(map[string]bool)
	for index, member := range inventory.Members {
		if problem := uiMemberProblem(member, scope, seen); problem != "" {
			return fmt.Sprintf("member %s: %s", choose(member.Key != "", member.Key, fmt.Sprint(index+1)), problem)
		}
		seen[member.Key] = true
	}
	if scope.Kind == "flow" {
		return uiFlowOrderProblem(inventory.Members)
	}
	return ""
}

func uiMemberProblem(member UiInventoryMember, scope UiScope, seen map[string]bool) string {
	switch {
	case !uiKeyPattern.MatchString(member.Key):
		return "key must use lowercase letters, digits, and hyphens"
	case seen[member.Key]:
		return "duplicate member key"
	case !contains(uiMemberKinds[scope.Kind], member.Kind):
		return fmt.Sprintf("kind %q does not belong to a %s (%s)", member.Kind, scope.Kind,
			strings.Join(uiMemberKinds[scope.Kind], ", "))
	case strings.TrimSpace(member.Title) == "":
		return "title is empty"
	case !uiDigestPattern.MatchString(member.SourceDigest):
		return "sourceDigest must be sha256:<64 lowercase hex>"
	case scope.Kind != "flow" && member.Order != 0:
		return "order applies only to flow checkpoints"
	case len(member.Variants) == 0:
		return "variants must list at least one planned variant"
	}
	if problem := uiScreenFieldsProblem(member); problem != "" {
		return problem
	}
	for _, reference := range []*UiReference{member.Design, member.Implementation} {
		if reference != nil && !uiDigestPattern.MatchString(reference.Digest) {
			return "a design or implementation reference needs a sha256 digest"
		}
	}
	for _, variant := range sortedKeys(member.Variants) {
		if _, planned := scope.variant(variant); !planned {
			return fmt.Sprintf("variant %q is not planned for the scope", variant)
		}
		if problem := uiKindsProblem(variant, member.Variants[variant]); problem != "" {
			return problem
		}
	}
	for _, variant := range sortedKeys(member.Designs) {
		if problem := designCellProblem(member, variant, member.Designs[variant]); problem != "" {
			return problem
		}
	}
	return ""
}

// uiMaxElementTypes and uiMaxElementCount bound a member's element counts.
const (
	uiMaxElementTypes = 50
	uiMaxElementCount = 100000
)

// uiScreenFieldsProblem checks a member's optional screen key, which only a
// checkpoint, screen, or state may carry, and its element counts.
//
// @implements req.appmap.73b120ec7b6b
func uiScreenFieldsProblem(member UiInventoryMember) string {
	switch {
	case member.Screen != "" && !contains([]string{"checkpoint", "screen", "state"}, member.Kind):
		return fmt.Sprintf("field screen does not apply to a %s", member.Kind)
	case member.Screen != "" && !uiKeyPattern.MatchString(member.Screen):
		return "field screen must use lowercase letters, digits, and hyphens"
	}
	return uiElementsProblem(member.Elements)
}

// uiElementsProblem checks element counts: at most 50 types, each matching
// the UI key pattern with a count from 0 to 100000.
//
// @implements req.appmap.73b120ec7b6b
func uiElementsProblem(elements map[string]int) string {
	if len(elements) > uiMaxElementTypes {
		return fmt.Sprintf("field elements names %d element types, at most %d are allowed", len(elements),
			uiMaxElementTypes)
	}
	for _, name := range sortedKeys(elements) {
		switch count := elements[name]; {
		case !uiKeyPattern.MatchString(name):
			return fmt.Sprintf("field elements has the type %q, which must use lowercase letters, digits, and "+
				"hyphens", name)
		case count < 0 || count > uiMaxElementCount:
			return fmt.Sprintf("field elements counts %d %s, which must lie between 0 and %d", count, name,
				uiMaxElementCount)
		}
	}
	return ""
}

// designCellProblem checks the shape of one design declaration: a listed
// variant, and exactly one of a design reference and a not-applicable reason.
//
// @implements req.designcoverage.0b41bc7979f5
func designCellProblem(member UiInventoryMember, variant string, cell UiDesignCell) string {
	field := "designs." + variant
	design := cell.Locator != "" || cell.Selector != "" || cell.Digest != "" || cell.Thumbnail != nil
	switch {
	case member.Variants[variant] == nil:
		return fmt.Sprintf("%s declares a design for variant %q, which the member does not list", field, variant)
	case design && cell.NotApplicable != "":
		return field + " declares both a design and a notApplicable reason"
	case !design && strings.TrimSpace(cell.NotApplicable) == "":
		return field + " needs a locator with a digest, or a notApplicable reason"
	case design && strings.TrimSpace(cell.Locator) == "":
		return field + ".locator is empty"
	case design && !uiDigestPattern.MatchString(cell.Digest):
		return field + ".digest must be sha256:<64 lowercase hex>"
	}
	return ""
}

// sortedKeys lists a map's keys in order.
func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func uiKindsProblem(variant string, kinds []string) string {
	if len(kinds) == 0 {
		return fmt.Sprintf("variant %s lists no capture kinds", variant)
	}
	seen := make(map[string]bool)
	for _, kind := range kinds {
		switch {
		case !contains(uiCaptureKinds, kind):
			return fmt.Sprintf("variant %s lists capture kind %q; kinds are render, recording, accessibility, "+
				"and interaction", variant, kind)
		case seen[kind]:
			return fmt.Sprintf("variant %s lists capture kind %s twice", variant, kind)
		}
		seen[kind] = true
	}
	return ""
}

// uiMemberReferenceProblem checks a member reference: contained, and its
// bytes match its digest. It reads nothing for an unsafe reference.
func uiMemberReferenceProblem(root string, reference *UiReference) string {
	if reference == nil {
		return ""
	}
	content, problem, err := readContained(root, reference.Ref, uiHardLimits.ImageBytes)
	switch {
	case problem != "":
		return fmt.Sprintf("reference %s is unsafe: %s", reference.Ref, problem)
	case err != nil:
		return fmt.Sprintf("reference %s cannot be read", reference.Ref)
	case uiContentDigest(content) != reference.Digest:
		return fmt.Sprintf("reference %s does not match its digest", reference.Ref)
	}
	return ""
}

// uiFlowOrderProblem requires flow checkpoints to be numbered 1, 2, … in the
// written order.
func uiFlowOrderProblem(members []UiInventoryMember) string {
	for index, member := range members {
		if member.Order != index+1 {
			return fmt.Sprintf("member %s: flow checkpoints must be ordered 1 to %d in sequence", member.Key,
				len(members))
		}
	}
	return ""
}

// canonicalInventory sorts members by order and key, sorts each variant's
// kinds in the canonical kind order, and computes the digest.
func canonicalInventory(inventory UiAdapterInventoryV1) UiAdapterInventoryV1 {
	members := make([]UiInventoryMember, 0, len(inventory.Members))
	for _, member := range inventory.Members {
		variants := make(map[string][]string, len(member.Variants))
		for variant, kinds := range member.Variants {
			sorted := append([]string{}, kinds...)
			sort.Slice(sorted, func(i, j int) bool {
				return slices.Index(uiCaptureKinds, sorted[i]) < slices.Index(uiCaptureKinds, sorted[j])
			})
			variants[variant] = sorted
		}
		member.Variants = variants
		members = append(members, member)
	}
	sort.SliceStable(members, func(i, j int) bool {
		if members[i].Order != members[j].Order {
			return members[i].Order < members[j].Order
		}
		return members[i].Key < members[j].Key
	})
	inventory.Members = members
	inventory.Digest = uiInventoryDigest(inventory)
	return inventory
}

// uiInventoryDigest fingerprints the canonical members of a scope. Provider
// version and revision metadata, design thumbnails, and element counts are
// not part of it; a screen key is.
//
// @implements req.designcoverage.0b41bc7979f5
// @implements req.appmap.73b120ec7b6b
func uiInventoryDigest(inventory UiAdapterInventoryV1) string {
	payload, _ := json.Marshal(struct {
		Scope   string              `json:"scope"`
		Members []UiInventoryMember `json:"members"`
	}{inventory.Scope, withoutDisplayOnly(inventory).Members})
	return uiContentDigest(payload)
}

// memberFingerprint is a member's canonical fields apart from its order and
// its design thumbnails.
func memberFingerprint(member UiInventoryMember) string {
	member = memberWithoutThumbnails(member)
	member.Order, member.Elements = 0, nil
	content, _ := json.Marshal(member)
	return string(content)
}

// withoutThumbnails returns an inventory whose design declarations carry no
// thumbnail, as the approved snapshot stores it; element counts stay.
func withoutThumbnails(inventory UiAdapterInventoryV1) UiAdapterInventoryV1 {
	members := make([]UiInventoryMember, 0, len(inventory.Members))
	for _, member := range inventory.Members {
		members = append(members, memberWithoutThumbnails(member))
	}
	inventory.Members = members
	return inventory
}

// withoutDisplayOnly returns an inventory without its display-only fields:
// design thumbnails and element counts.
func withoutDisplayOnly(inventory UiAdapterInventoryV1) UiAdapterInventoryV1 {
	inventory = withoutThumbnails(inventory)
	members := make([]UiInventoryMember, 0, len(inventory.Members))
	for _, member := range inventory.Members {
		member.Elements = nil
		members = append(members, member)
	}
	inventory.Members = members
	return inventory
}

func memberWithoutThumbnails(member UiInventoryMember) UiInventoryMember {
	if member.Designs == nil {
		return member
	}
	designs := make(map[string]UiDesignCell, len(member.Designs))
	for variant, cell := range member.Designs {
		cell.Thumbnail = nil
		designs[variant] = cell
	}
	member.Designs = designs
	return member
}

// compareInventories classifies the members of current against approved:
// added and removed keys, flow checkpoints whose position changed, and
// stable keys whose other canonical fields changed.
//
// @implements req.uiverification.60bc8df8a692
func compareInventories(approved, current *UiAdapterInventoryV1) UiInventoryDelta {
	delta := UiInventoryDelta{Added: []string{}, Removed: []string{}, Moved: []string{}, Changed: []string{}}
	if approved == nil || current == nil {
		return delta
	}
	before := make(map[string]UiInventoryMember, len(approved.Members))
	for _, member := range approved.Members {
		before[member.Key] = member
	}
	after := make(map[string]bool, len(current.Members))
	for _, member := range current.Members {
		after[member.Key] = true
		previous, existed := before[member.Key]
		switch {
		case !existed:
			delta.Added = append(delta.Added, member.Key)
			continue
		case previous.Order != member.Order:
			delta.Moved = append(delta.Moved, member.Key)
		}
		if memberFingerprint(previous) != memberFingerprint(member) {
			delta.Changed = append(delta.Changed, member.Key)
		}
	}
	for _, member := range approved.Members {
		if !after[member.Key] {
			delta.Removed = append(delta.Removed, member.Key)
		}
	}
	for _, keys := range [][]string{delta.Added, delta.Removed, delta.Moved, delta.Changed} {
		sort.Strings(keys)
	}
	return delta
}

// uiCapture is one required capture: a kind of one member and variant.
type uiCapture struct {
	ID, Scope, Member, Variant, Kind string
}

// requiredCaptures lists exactly the member, variant, and kind combinations
// an inventory declares, in member order, then the scope's variant order,
// then the canonical kind order. No other combination is required.
//
// @implements req.uiverification.e6c41d679531
func requiredCaptures(scope UiScope, inventory *UiAdapterInventoryV1) []uiCapture {
	captures := make([]uiCapture, 0)
	if inventory == nil {
		return captures
	}
	for _, member := range inventory.Members {
		for _, variant := range scope.Variants {
			for _, kind := range member.Variants[variant.Key] {
				captures = append(captures, uiCapture{
					ID:    strings.Join([]string{scope.ID, member.Key, variant.Key, kind}, "."),
					Scope: scope.ID, Member: member.Key, Variant: variant.Key, Kind: kind,
				})
			}
		}
	}
	return captures
}

// member returns an inventory member by key.
func (inventory *UiAdapterInventoryV1) member(key string) (UiInventoryMember, bool) {
	if inventory == nil {
		return UiInventoryMember{}, false
	}
	for _, member := range inventory.Members {
		if member.Key == key {
			return member, true
		}
	}
	return UiInventoryMember{}, false
}
