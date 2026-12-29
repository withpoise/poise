package poise

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type Setup struct {
	Root    string   `json:"root"`
	Repo    string   `json:"repo"`
	Created []string `json:"created"`
	CI      bool     `json:"ci"`
}

const (
	configPath   = ".poise/config.json"
	workflowPath = ".github/workflows/poise.yml"
)

// Init adds project files without replacing user-owned content. An empty
// workflow skips CI setup. The caller chooses the distribution's template.
func Init(dir, workflow string) (Setup, error) {
	var result Setup
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return result, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return result, err
	}
	path, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return result, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return result, err
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}}
	result = Setup{Root: path, Created: []string{}, CI: workflow != ""}
	if err = c.setupDirectory(".poise", false); err != nil {
		return Setup{}, err
	}
	if err = c.setupDirectory(".poise/links", false); err != nil {
		return Setup{}, err
	}
	id, create, err := c.projectID()
	if err != nil {
		return Setup{}, err
	}
	result.Repo = id
	if result.CI {
		if err = c.addWorkflow(&result, workflow); err != nil {
			return Setup{}, err
		}
	}
	if err = c.setupDirectory(".poise", true); err != nil {
		return Setup{}, err
	}
	if create {
		body := fmt.Sprintf("{\n  \"format\": 1,\n  \"repo\": %q\n}\n", id)
		if err = c.create(&result, configPath, body); err != nil {
			return Setup{}, err
		}
	}
	return result, c.setupDirectory(".poise/links", true)
}

func (c *checkout) projectID() (string, bool, error) {
	err := c.decode(configPath, &c.config)
	if err == nil {
		if c.config.Format != 1 || !identifier.MatchString(c.config.Repo) {
			return "", false, fmt.Errorf("invalid %s", configPath)
		}
		return c.config.Repo, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	rows, err := fs.ReadDir(c.root.FS(), ".poise")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	if len(rows) > 0 {
		return "", false, fmt.Errorf("found .poise without config.json. Restore the original configuration first")
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("repo_%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), true, nil
}

func (c *checkout) setupDirectory(name string, create bool) error {
	info, err := c.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		if create {
			return c.root.Mkdir(name, 0o755)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s must be an ordinary directory", name)
	}
	return nil
}

func (c *checkout) create(result *Setup, name, body string) error {
	f, err := c.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(body)
	if err = f.Close(); err != nil || writeErr != nil {
		return errors.Join(writeErr, err)
	}
	result.Created = append(result.Created, name)
	return nil
}

func (c *checkout) addWorkflow(result *Setup, workflow string) error {
	for _, name := range []string{".github", ".github/workflows"} {
		if err := c.setupDirectory(name, true); err != nil {
			return err
		}
	}
	if err := c.regular(workflowPath, false); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return c.create(result, workflowPath, workflow)
		}
		return err
	}
	data, err := fs.ReadFile(c.root.FS(), workflowPath)
	if err != nil {
		return err
	}
	if string(data) != workflow {
		return fmt.Errorf("refusing to overwrite %s", workflowPath)
	}
	return nil
}
