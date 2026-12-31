package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func TestScanDiscoversGitAndNonGitCities(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	rootA := filepath.Join(home, "projects", "alpha")
	rootB := filepath.Join(home, "projects", "beta")
	require.NoError(t, os.MkdirAll(rootA, 0o750))
	require.NoError(t, os.MkdirAll(rootB, 0o750))
	_, err := city.Init(rootA, city.Options{Name: "Alpha"})
	require.NoError(t, err)
	_, err = city.Init(rootB, city.Options{Name: "Beta"})
	require.NoError(t, err)

	// Personal folder city should be skipped unless roots target it.
	docs := filepath.Join(home, "Documents", "secret-city")
	require.NoError(t, os.MkdirAll(docs, 0o750))
	_, err = city.Init(docs, city.Options{Name: "DocsCity"})
	require.NoError(t, err)

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"scan", "--roots", filepath.Join(home, "projects"), "--json"})
	require.NoError(t, cmd.Execute())

	var found []scanResult
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &found))
	require.Len(t, found, 2)
	names := []string{found[0].Name, found[1].Name}
	assert.Contains(t, names, "Alpha")
	assert.Contains(t, names, "Beta")
}

func TestScanSkipsPersonalRootsByDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	docs := filepath.Join(home, "Documents", "only-here")
	require.NoError(t, os.MkdirAll(docs, 0o750))
	_, err := city.Init(docs, city.Options{Name: "Hidden"})
	require.NoError(t, err)

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"scan", "--roots", home, "--json"})
	require.NoError(t, cmd.Execute())

	var found []scanResult
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &found))
	assert.Empty(t, found)

	stdout.Reset()
	cmd = NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"scan", "--roots", docs, "--json"})
	require.NoError(t, cmd.Execute())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &found))
	require.Len(t, found, 1)
	assert.Equal(t, "Hidden", found[0].Name)
}
