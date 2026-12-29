package sqlitestore

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/chipskein/cade/internal/storage"
)

// SyncSecret implements storage.SyncSecrets.
func (s *Store) SyncSecret(ctx context.Context, name storage.SyncSecret) ([]byte, error) {
	encoded, err := s.setting(ctx, string(name))
	if err != nil || encoded == "" {
		return nil, err
	}
	secret, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("read the secret %q, expected base64 of %d characters: %w", name, len(encoded), err)
	}
	return secret, nil
}

// SetSyncSecret implements storage.SyncSecrets.
func (s *Store) SetSyncSecret(ctx context.Context, name storage.SyncSecret, secret []byte) error {
	return putSetting(ctx, s.db, string(name), base64.StdEncoding.EncodeToString(secret))
}
