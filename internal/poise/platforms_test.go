package poise

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformDiscoveryKeepsEvidenceSeparate(t *testing.T) {
	f := nativeFixture(t)
	f.call(0, "check", "--save")
	put(t, f.root, "Price.swift", "func price() {}\n")
	put(t, f.root, "PriceTest.kt", "@Test fun rounds() {}\n")
	f.Languages = func(ext string, sources map[string]string) ([]Candidate, error) {
		if ext == ".kt" {
			return []Candidate{{Target: Target{Name: "Price.rounds", Path: "PriceTest.kt"}, Kind: "test", Line: 1}}, nil
		}
		if sources["Price.swift"] == "func price() {}\n" {
			return []Candidate{{Target: Target{Path: "Price.swift", Name: "price"}, Kind: "symbol", Line: 1}}, nil
		}
		return nil, nil
	}
	if n := len(entries(f.call(0, "discover", "Price.swift", "PriceTest.kt")["candidates"])); n != 2 {
		t.Fatal(n)
	}
	args := []string{
		"--platform", "mobile", "--rule", "rounding", "--code", "Price.swift#price", "--test",
		"PriceTest.kt#Price.rounds",
	}
	f.call(0, "link", append(args, "--dry-run")...)
	if _, err := os.Stat(filepath.Join(f.root, platformFile)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	f.call(0, "link", args...)
	if !truth(f.call(0, "link", args...)["unchanged"]) {
		t.Fatal("not idempotent")
	}
	f.call(0, "link", "--rule", "rounding", "--platform", "web", "--symbol", "split", "--check", "extra_cent",
		"--journey", "share")
	groups := platformGroups(t, f)
	mobile, web := groups[0], groups[1]
	if entries(mobile["tests"])[0]["status"] != "discovered" ||
		len(entries(mobile["steps"]))+len(entries(mobile["checks"])) != 0 {
		t.Fatal(mobile)
	}
	if entries(web["checks"])[0]["result"] != "passed" || entries(web["steps"])[0]["journeyResult"] != "passed" {
		t.Fatal(web)
	}
	put(t, f.root, "Price.swift", "func renamed() {}")
	if entries(platformGroups(t, f)[0]["code"])[0]["status"] != "missing" {
		t.Fatal("missing symbol silently rebound")
	}
	f.Languages = nil
	if entries(platformGroups(t, f)[0]["tests"])[0]["status"] != "adapter unavailable" {
		t.Fatal("missing adapter")
	}
}

func platformGroups(t *testing.T, f workflowFixture) []object {
	t.Helper()
	v, err := Show(f.root, ShowOptions{Rule: "rounding", Last: true, Languages: f.Languages})
	if err != nil {
		t.Fatal(err)
	}
	groups := entries(entries(v["rules"])[0]["platforms"])
	if len(groups) != 2 {
		t.Fatal(groups)
	}
	return groups
}

func TestRefuseInvalidPlatformLinks(t *testing.T) {
	f := nativeFixture(t)
	put(t, f.root, "Calc.go", "package calc\nfunc Cost(){}\nfunc Cost(){}\n")
	for _, pair := range [][]string{
		{"--check", "reader"},
		{"--symbol", "open"},
		{"--journey", "unknown"},
		{"--code", "Calc.go#Cost"},
		{"--code", "../file#x"},
		{"--test", "Calc.go#Cost"},
		{"--test", "missing.swift#test"},
	} {
		args := append([]string{"--rule", "rounding", "--platform", "ios"}, pair...)
		if _, err := f.Command(f.root, "link", args, true); err == nil {
			t.Error(pair)
		}
	}
	if _, err := os.Stat(filepath.Join(f.root, platformFile)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
