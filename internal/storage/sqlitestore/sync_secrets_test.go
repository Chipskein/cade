package sqlitestore

import (
	"bytes"
	"context"
	"testing"

	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func TestSyncSecretsAreKeptAndReplaced(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if secret, err := store.SyncSecret(ctx, storage.PackageKey); err != nil || secret != nil {
		t.Fatalf("expected no key yet, got %d bytes (err %v)", len(secret), err)
	}
	for _, key := range [][]byte{{0, 1, 255}, {9}} {
		testcheck.NoError(t, store.SetSyncSecret(ctx, storage.PackageKey, key))
		if secret, err := store.SyncSecret(ctx, storage.PackageKey); err != nil || !bytes.Equal(secret, key) {
			t.Fatalf("expected %v back, got %v (err %v)", key, secret, err)
		}
	}
}
