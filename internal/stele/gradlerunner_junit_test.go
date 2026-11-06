package stele

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// @verifies scn.testrunners.177a00000002.unit
func TestGradleReportSuiteContainers(t *testing.T) {
	for _, test := range []struct {
		name string
		xml  string
		want map[string]string
	}{
		{
			name: "flat",
			xml:  `<testsuite><testcase classname="a.B" name="passes"/></testsuite>`,
			want: map[string]string{"a.B\x00passes": reportPassed},
		},
		{
			name: "AGP wrapper",
			xml: `<testsuites tests="1" failures="0" errors="0" skipped="0">
  <testsuite name="a.B"><testcase classname="a.B" name="passes"/></testsuite>
</testsuites>`,
			want: map[string]string{"a.B\x00passes": reportPassed},
		},
		{
			name: "nested suites and outcomes",
			xml: `<testsuites>
  <testsuite>
    <testcase classname="a.B" name="passes"/>
    <testsuite>
      <testcase classname="a.B" name="fails"><failure/></testcase>
      <testcase classname="a.B" name="errors"><error/></testcase>
      <testcase classname="a.B" name="skips"><skipped/></testcase>
    </testsuite>
  </testsuite>
  <testsuite><testcase classname="a.B" name="passes"/></testsuite>
</testsuites>`,
			want: map[string]string{
				"a.B\x00passes": reportPassed,
				"a.B\x00fails":  reportFailed,
				"a.B\x00errors": reportFailed,
				"a.B\x00skips":  reportSkipped,
			},
		},
		{
			name: "parameter aggregation across suites",
			xml: `<testsuites>
  <testsuite><testcase classname="a.B" name="varies[0]"><failure/></testcase></testsuite>
  <testsuite>
    <testcase classname="a.B" name="varies[1]"/>
    <testcase classname="a.B" name="varies[2]"><skipped/></testcase>
  </testsuite>
</testsuites>`,
			want: map[string]string{
				"a.B\x00varies":    reportFailed,
				"a.B\x00varies[0]": reportFailed,
				"a.B\x00varies[1]": reportPassed,
				"a.B\x00varies[2]": reportSkipped,
			},
		},
		{
			name: "empty",
			xml:  `<testsuites><testsuite/></testsuites>`,
			want: map[string]string{},
		},
		{
			name: "malformed after a case",
			xml:  `<testsuites><testsuite><testcase classname="a.B" name="notPassed"/></testsuites>`,
			want: map[string]string{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "TEST-result.xml"), []byte(test.xml), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := readGradleReports(dir); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("readGradleReports() = %#v, want %#v", got, test.want)
			}
		})
	}
}
