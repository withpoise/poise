package stele

import (
	"slices"
	"testing"
)

// @verifies scn.languageadapters.ef43545fbba3.integration
func TestBuiltInAdaptersAnswerCoresRequest(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	writeFixture(t, root, "internal/cart/cart_test.go", "package cart\n\nimport \"testing\"\n\n"+
		"// @verifies scn.demo.bbbbbbbbbbbb.unit\nfunc TestAdd(t *testing.T) {}\n")
	writeFixture(t, root, "src/cart.ts", "// @implements req.demo.aaaaaaaaaaaa\nexport function total() {}\n")
	writeFixture(t, root, "src/checkout.tsx", "// @presents ui.checkout.0a1b2c3d4e5f\n"+
		"export function CheckoutPage() {\n  return <main />;\n}\n")
	writeFixture(t, root, "tests/checkout.test.ts", "import test from \"node:test\";\n"+
		"// @captures ui.checkout.0a1b2c3d4e5f\ntest(\"checkout captures\", () => {});\n"+
		"// @verifies scn.demo.bbbbbbbbbbbb.e2e\ntest(\"totals\", () => {});\n")
	scan, err := analyzeLanguages(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0)
	for _, anchor := range slices.Concat(scan.behavioral, scan.ui) {
		got = append(got, anchor.Kind+" "+anchor.Annotation+" "+anchor.Path+"#"+pointerValue(anchor.Selector))
	}
	slices.Sort(got)
	want := []string{
		"code implements internal/cart/cart.go#Add",
		"code implements src/cart.ts#total",
		"code presents src/checkout.tsx#CheckoutPage",
		"test captures tests/checkout.test.ts#checkout captures",
		"test verifies internal/cart/cart_test.go#TestAdd",
		"test verifies tests/checkout.test.ts#totals",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("anchors =\n%v\nwant\n%v", got, want)
	}
	if len(scan.adapters) != 2 || scan.adapters[0].Name != "stele-go" || scan.adapters[1].Name != "stele-typescript" {
		t.Fatalf("adapters = %#v", scan.adapters)
	}
}
