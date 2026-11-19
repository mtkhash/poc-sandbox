// Package keystore は、利用者ごとの鍵の DB（keys）への口（day60 ステップ3）。datakey.Store を満たす。
// sns とは別の DB・別のロール（sns_keys）なので、sns の dump に鍵は入らない
package keystore

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

func (s *Store) Insert(ctx context.Context, id uuid.UUID, dekEnc []byte) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_keys (user_id, dek_enc) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, dekEnc)
	return err
}

func (s *Store) Load(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]byte, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_id, dek_enc FROM user_keys WHERE user_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]byte{}
	for rows.Next() {
		var id uuid.UUID
		var enc []byte
		if err := rows.Scan(&id, &enc); err != nil {
			return nil, err
		}
		out[id] = enc
	}
	return out, rows.Err()
}

func (s *Store) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_keys WHERE user_id = $1`, id)
	return err
}
