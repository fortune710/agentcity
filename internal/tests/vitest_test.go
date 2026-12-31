package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVitestJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		fixture    string
		wantSource string
		wantErr    bool
		wantCases  int
		wantFailed int
		wantFile   string
	}{
		{name: "vitest pass", fixture: "vitest_pass.json", wantSource: "vitest", wantCases: 2, wantFile: "internal/layout/packer.test.ts"},
		{name: "vitest fail", fixture: "vitest_fail.json", wantSource: "vitest", wantCases: 2, wantFailed: 1, wantFile: "/repo/internal/layout/packer.test.ts"},
		{name: "vitest skipped", fixture: "vitest_skipped.json", wantSource: "vitest", wantCases: 2, wantFile: "internal/layout/packer.test.ts"},
		{name: "malformed", fixture: "vitest_malformed.json", wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", tt.fixture))
			require.NoError(t, err)

			report, err := ParseVitestJSON(data)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, report)
			assert.Equal(t, tt.wantSource, report.Source)
			require.Len(t, report.Cases, tt.wantCases)
			assert.Equal(t, tt.wantFile, report.Cases[0].File)

			failed := 0
			for _, c := range report.Cases {
				if c.Status == CaseFail {
					failed++
				}
			}
			assert.Equal(t, tt.wantFailed, failed)
		})
	}
}

func TestParseVitestJSONEmptyObject(t *testing.T) {
	t.Parallel()
	report, err := ParseVitestJSON([]byte(`{}`))
	require.NoError(t, err)
	assert.Empty(t, report.Cases)
}

func TestParseJestJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fixture    string
		wantFailed int
		wantFile   string
	}{
		{fixture: "jest_pass.json", wantFile: "src/math.test.js"},
		{fixture: "jest_fail.json", wantFailed: 1, wantFile: "src/math.spec.js"},
	}
	for _, tt := range cases {
		tt := tt
		t.Run(tt.fixture, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", tt.fixture))
			require.NoError(t, err)
			report, err := ParseJestJSON(data)
			require.NoError(t, err)
			assert.Equal(t, "jest", report.Source)
			require.Len(t, report.Cases, 1)
			assert.Equal(t, tt.wantFile, report.Cases[0].File)
			failed := 0
			if report.Cases[0].Status == CaseFail {
				failed++
			}
			assert.Equal(t, tt.wantFailed, failed)
		})
	}
}
