package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/jensvansteen/stele/internal/stele"
)

const appMapFixtureDirectory = "fixtures/app-map/v1"

// appMapScript is the app map corpus's fixture.json: the project to copy,
// its commit, the `stele ui` commands that discover, capture, and catalog it
// through the project's scripted adapter, and the maps the generator
// composes.
type appMapScript struct {
	Project string       `json:"project"`
	Commit  commitScript `json:"commit"`
	// Copy lists the files placed before the commands run, such as the images
	// a record's captures name under artifacts/ui/.
	Copy []struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"copy"`
	UI []struct {
		Arguments []string `json:"args"`
		Exit      int      `json:"exit"`
	} `json:"ui"`
	Maps []struct {
		File string `json:"file"`
	} `json:"maps"`
}

// appMapCorpus is the app map corpus's fixture.json.
type appMapCorpus struct {
	Projects []appMapScript `json:"projects"`
}

func readAppMapCorpus(directory string) (appMapCorpus, error) {
	var fixtures appMapCorpus
	content, err := os.ReadFile(filepath.Join(directory, "fixture.json"))
	if err != nil {
		return fixtures, err
	}
	if err := json.Unmarshal(content, &fixtures); err != nil {
		return fixtures, fmt.Errorf("invalid fixture.json: %w", err)
	}
	return fixtures, nil
}

// generateAppMaps prepares every app map fixture project and composes its
// scripted maps with the real composer.
//
// @implements req.appmap.efa906576b26
// @implements req.appmap.f1fcbf8ae120
func generateAppMaps(directory string) (map[string][]byte, error) {
	fixtures, err := readAppMapCorpus(directory)
	if err != nil {
		return nil, err
	}
	maps := make(map[string][]byte)
	for _, fixture := range fixtures.Projects {
		if err := generateAppMapFiles(directory, fixture, maps); err != nil {
			return nil, err
		}
	}
	return maps, nil
}

func generateAppMapFiles(directory string, fixture appMapScript, maps map[string][]byte) error {
	parent, err := os.MkdirTemp("", "stele-app-map-fixture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(parent) }()
	// The map names a project by its directory, so the prepared project
	// keeps the committed project's directory name.
	root := filepath.Join(parent, path.Base(fixture.Project))
	if err := prepareAppMap(directory, fixture, root); err != nil {
		return err
	}
	for _, wanted := range fixture.Maps {
		appMap, err := stele.ComposeAppMap(root, stele.AppMapRequest{})
		if err != nil {
			return err
		}
		if maps[wanted.File], err = stele.CanonicalAppMapJSON(appMap); err != nil {
			return err
		}
	}
	return nil
}

// materializeAppMap prepares the named project of the app map corpus in root.
func materializeAppMap(directory, name, root string) error {
	fixtures, err := readAppMapCorpus(directory)
	if err != nil {
		return err
	}
	for _, fixture := range fixtures.Projects {
		if path.Base(fixture.Project) == name {
			return prepareAppMap(directory, fixture, root)
		}
	}
	return fmt.Errorf("fixture.json has no project %q: %w", name, errUnknownProject)
}

// prepareAppMap copies a fixture project into root as a fresh repository
// with one deterministic commit, then runs the scripted `stele ui` commands
// and requires each exit code.
func prepareAppMap(directory string, fixture appMapScript, root string) error {
	if err := copyTree(filepath.Join(directory, filepath.FromSlash(fixture.Project)), root); err != nil {
		return err
	}
	if _, err := commit(root, fixture.Commit); err != nil {
		return err
	}
	for _, file := range fixture.Copy {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.From)))
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(file.To))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
	}
	for _, command := range fixture.UI {
		var output bytes.Buffer
		arguments := append(append([]string{"ui"}, command.Arguments...), "--root", root)
		if code := stele.Run(arguments, &output, &output); code != command.Exit {
			return fmt.Errorf("stele %s exited with %d, not %d:\n%s",
				strings.Join(arguments[:len(command.Arguments)+1], " "), code, command.Exit, output.String())
		}
	}
	return nil
}
