package poise

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const lastFile = ".poise/.local/last-check.json"

type saveRun struct {
	root    *os.Root
	dir, id string
}

func (s *saveRun) close() { _ = s.root.Close() }

func beginSave(dir string, r *Report) (*saveRun, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	var id [16]byte
	rand.Read(id[:])
	r.ID = fmt.Sprintf("run_%x", id)
	s := &saveRun{root, dir, r.ID}
	if err = s.prepare(); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *saveRun) prepare() error {
	c := checkout{root: s.root, files: map[string]string{}}
	if err := c.regular(".poise", true); err != nil {
		return err
	}
	if err := s.root.Mkdir(".poise/.local", 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	if err := c.regular(".poise/.local", true); err != nil {
		return fmt.Errorf("expected ordinary directory at .poise/.local: %w", err)
	}
	const ignore = ".poise/.local/.gitignore"
	f, err := s.root.OpenFile(ignore, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.WriteString("*\n")
		_ = f.Close()
	}
	if err != nil && !os.IsExist(err) {
		return err
	}
	data, err := c.read(ignore)
	if err != nil || string(data) != "*\n" && string(data) != "*" {
		return fmt.Errorf("local cache must be ignored by Git")
	}
	return s.write(map[string]any{"incomplete": true, "id": s.id, "pid": os.Getpid()})
}

func (s *saveRun) write(value any) error {
	c := checkout{root: s.root}
	if err := c.regular(".poise/.local", true); err != nil {
		return fmt.Errorf("expected ordinary directory at .poise/.local: %w", err)
	}
	name := ".poise/.local/" + s.id + ".tmp"
	f, err := s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = s.root.Remove(name) }()
	err = json.NewEncoder(f).Encode(value)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(filepath.Join(s.dir, name), filepath.Join(s.dir, lastFile))
}

func (s *saveRun) finish(r any) error {
	var current struct {
		ID         string
		Incomplete bool
	}
	c := checkout{root: s.root, files: map[string]string{}}
	if err := c.decode(lastFile, &current); err != nil {
		return err
	}
	if current.ID != s.id || !current.Incomplete {
		return fmt.Errorf("saved check replaced during execution")
	}
	return s.write(r)
}
