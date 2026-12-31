package tests

import "testing"

func FuzzParseVitestJSON(f *testing.F) {
	f.Add([]byte(`{"testResults":[]}`))
	f.Add([]byte(`{"success":true,"testResults":[{"name":"a.test.ts","assertionResults":[{"fullName":"a","status":"passed"}]}]}`))
	f.Add([]byte(`not-json`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseVitestJSON(data)
		_, _ = ParseJestJSON(data)
	})
}

func FuzzParseJUnitXML(f *testing.F) {
	f.Add([]byte(`<testsuites></testsuites>`))
	f.Add([]byte(`<testsuite><testcase name="TestA"><failure message="x">y</failure></testcase></testsuite>`))
	f.Add([]byte(`<broken`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseJUnitXML(data)
	})
}
