//go:build integration

package server

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mongodb"
)

var mongoURI string

func TestMain(m *testing.M) {
	os.Exit(runWithContainers(m))
}

func runWithContainers(m *testing.M) int {
	ctx := context.Background()
	container, err := mongodb.Run(ctx, "mongo:7")
	defer func() { _ = testcontainers.TerminateContainer(container) }()
	if err == nil {
		mongoURI, err = container.ConnectionString(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "start mongo:", err)
		return 1
	}
	return m.Run()
}

// testStore returns a store on its own database with the indexes in place.
func testStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	store, err := Connect(ctx, mongoURI, "test_"+newID("")[:12])
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = store.db.Drop(ctx)
		_ = store.Close(ctx)
	})
	require.NoError(t, store.EnsureIndexes(ctx))
	return store
}
