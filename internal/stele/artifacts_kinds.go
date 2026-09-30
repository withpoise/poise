package stele

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// designImageSignatures are the leading bytes of the design image types
// Stele stores with their own type and serves in a review.
var designImageSignatures = []struct {
	prefix    []byte
	offset    int
	mediaType string
}{
	{[]byte("\x89PNG\r\n\x1a\n"), 0, "image/png"},
	{[]byte("\xff\xd8\xff"), 0, "image/jpeg"},
	{[]byte("WEBP"), 8, "image/webp"},
}

// designImageType is the image type that a file's leading bytes show, or ""
// for anything else.
func designImageType(head []byte) string {
	for _, signature := range designImageSignatures {
		end := signature.offset + len(signature.prefix)
		if len(head) >= end && bytes.Equal(head[signature.offset:end], signature.prefix) {
			if signature.mediaType == "image/webp" && !bytes.HasPrefix(head, []byte("RIFF")) {
				continue
			}
			return signature.mediaType
		}
	}
	return ""
}

// fileImageType reads the leading bytes of a contained file and returns its
// image type, or the generic binary type.
func fileImageType(root, reference string) string {
	absolute, problem := containedPath(root, reference)
	file, err := os.Open(absolute)
	if problem != "" || err != nil {
		return "application/octet-stream"
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, 12)
	read, _ := io.ReadFull(file, head)
	return choose(designImageType(head[:read]) != "", designImageType(head[:read]), "application/octet-stream")
}

// collectInventoryThumbnails adds the design coverage thumbnails of every
// stored inventory under artifacts/ui/inventories/, which Stele may mark as
// stored.
//
// @implements req.artifactstorage.bd85c6dc64cb
func (records *artifactRecords) collectInventoryThumbnails() {
	directory := filepath.Join(records.root, filepath.FromSlash(uiInventoryArtifacts))
	for _, path := range walkFiles(directory, func(file string) bool { return filepath.Ext(file) == ".json" }) {
		var inventory UiAdapterInventoryV1
		if readJSON(path, &inventory) {
			records.inventories[path] = &inventory
		}
		for _, member := range inventory.Members {
			for _, variant := range sortedKeys(member.Designs) {
				if thumbnail := member.Designs[variant].Thumbnail; thumbnail != nil &&
					uiDigestPattern.MatchString(thumbnail.Digest) {
					records.add(thumbnail.Digest, artifactRecord{
						path: thumbnail.Ref, contentType: thumbnail.MediaType, remote: thumbnail.Remote,
						set: func(remote *ArtifactRemote) { thumbnail.Remote = remote },
					})
				}
			}
		}
	}
}

// artifactPlan is the part of a UI verification plan that names design
// files.
type artifactPlan struct {
	Scopes []struct {
		ID     string   `json:"id"`
		Design UiDesign `json:"design"`
	} `json:"scopes"`
}

// collectDesignImages adds the design files of provider file that the UI
// plans under openspec/ name, and those that the stored and approved
// inventories of their scopes name. They are committed files, so they gain
// no remote reference.
//
// @implements req.artifactstorage.bd85c6dc64cb
func (records *artifactRecords) collectDesignImages() {
	plans := walkFiles(filepath.Join(records.root, "openspec"), func(file string) bool {
		return filepath.Base(file) == uiPlanFile
	})
	sort.Strings(plans)
	for _, path := range plans {
		var plan artifactPlan
		readJSON(path, &plan)
		for _, scope := range plan.Scopes {
			if scope.Design.Provider == uiFileProvider {
				records.addScopeDesigns(path, scope.ID, scope.Design)
			}
		}
	}
}

// addScopeDesigns adds a file scope's design and the design files of its
// stored and approved inventories.
func (records *artifactRecords) addScopeDesigns(plan, scope string, design UiDesign) {
	records.addDesign(design.Locator, design.Digest)
	for _, inventory := range []string{
		filepath.Join(records.root, filepath.FromSlash(uiInventoryArtifacts), scope+".json"),
		filepath.Join(filepath.Dir(plan), uiInventoriesDir, scope+".json"),
	} {
		var stored UiAdapterInventoryV1
		readJSON(inventory, &stored)
		for _, member := range stored.Members {
			for _, variant := range sortedKeys(member.Designs) {
				records.addDesign(member.Designs[variant].Locator, member.Designs[variant].Digest)
			}
		}
	}
}

// addDesign adds one design file with a digest, once per path.
func (records *artifactRecords) addDesign(locator, digest string) {
	known := false
	for _, record := range records.byDigest[digest] {
		known = known || record.path == locator
	}
	if locator != "" && uiDigestPattern.MatchString(digest) && !known {
		records.add(digest, artifactRecord{path: locator, contentType: fileImageType(records.root, locator)})
	}
}
