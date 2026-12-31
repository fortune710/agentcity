package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseJUnitXML(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		fixture    string
		wantErr    bool
		wantCases  int
		wantFailed int
		wantSkip   int
		wantFile   string
		wantSource string
	}{
		{name: "pytest pass", fixture: "pytest_pass.xml", wantCases: 2, wantFile: "tests/test_packer.py", wantSource: "junit"},
		{name: "pytest fail", fixture: "pytest_fail.xml", wantCases: 2, wantFailed: 1, wantFile: "tests/test_packer.py", wantSource: "junit"},
		{name: "gotestsum pass", fixture: "gotestsum_pass.xml", wantCases: 2, wantSource: "junit"},
		{name: "gotestsum fail", fixture: "gotestsum_fail.xml", wantCases: 2, wantFailed: 1, wantSource: "junit"},
		{name: "skipped", fixture: "junit_skipped.xml", wantCases: 1, wantSkip: 1, wantFile: "tests/test_packer.py", wantSource: "junit"},
		{name: "error counts as fail", fixture: "junit_error.xml", wantCases: 1, wantFailed: 1, wantSource: "junit"},
		{name: "malformed", fixture: "junit_malformed.xml", wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", tt.fixture))
			require.NoError(t, err)

			report, err := ParseJUnitXML(data)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, report)
			assert.Equal(t, tt.wantSource, report.Source)
			require.Len(t, report.Cases, tt.wantCases)
			if tt.wantFile != "" {
				assert.Equal(t, tt.wantFile, report.Cases[0].File)
			}

			failed, skipped := 0, 0
			for _, c := range report.Cases {
				switch c.Status {
				case CaseFail:
					failed++
				case CaseSkip:
					skipped++
				}
			}
			assert.Equal(t, tt.wantFailed, failed)
			assert.Equal(t, tt.wantSkip, skipped)
		})
	}
}

func TestParseJUnitXMLEmptySuites(t *testing.T) {
	t.Parallel()
	report, err := ParseJUnitXML([]byte(`<testsuites></testsuites>`))
	require.NoError(t, err)
	assert.Empty(t, report.Cases)
}
