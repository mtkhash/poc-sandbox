package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgreSQLに保存する実装。テーブルは db/migrations/ のSQLで作る
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Create(ctx context.Context, code, url string, expiresAt *time.Time) (Link, error) {
	l := Link{Code: code, URL: url}
	// nilの *time.Time はNULLとして渡る
	err := s.pool.QueryRow(ctx,
		`INSERT INTO links (code, url, expires_at) VALUES ($1, $2, $3) RETURNING clicks, created_at, expires_at`,
		code, url, expiresAt,
	).Scan(&l.Clicks, &l.CreatedAt, &l.ExpiresAt)

	// 23505 = unique_violation（codeのUNIQUE制約に引っかかった = コードの衝突）
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Link{}, ErrCodeDuplicate
	}
	if err != nil {
		return Link{}, err
	}
	return l, nil
}

func (s *PostgresStore) List(ctx context.Context) ([]Link, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT code, url, clicks, created_at, expires_at FROM links ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	// 列の並びとLinkのフィールドの並びが一致しているので、そのまま詰められる
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Link])
	if err != nil {
		return nil, err
	}
	return links, nil
}

func (s *PostgresStore) Delete(ctx context.Context, code string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM links WHERE code = $1`, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) Resolve(ctx context.Context, code string) (string, error) {
	// 「読んでから+1して書く」だと同時アクセスでカウントが抜けるので、UPDATEの1文で+1とURLの取得を同時に行う
	var url string
	err := s.pool.QueryRow(ctx,
		`UPDATE links SET clicks = clicks + 1
		 WHERE code = $1 AND (expires_at IS NULL OR expires_at > now())
		 RETURNING url`, code,
	).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return url, err
}

// 期限切れの行を消し、消した件数を返す（api cleanup から呼ぶ。day11）。
// 期限の判定はDBの時計（now()）で行う。Resolveと同じ時計なので、「リダイレクトはされないのに消えない」ずれが起きない。
// 何度実行しても結果は同じ（冪等）。
//
// batchSize 件ずつ区切って消し、区切りごとに確定する（day11 ステップ6-2）。1文でまとめて消すと、
// 途中で時間切れになった時に全部が巻き戻り、次の回も同じだけかかってまた巻き戻る（いつまでも消えない）。
// 区切れば、時間切れでもそれまでに消した分は残り、次の回は続きから消せる。
// エラーの時も、それまでに確定した件数を返す。batchSize が0以下なら区切らない（1文で消す）
func (s *PostgresStore) DeleteExpired(ctx context.Context, batchSize int) (int64, error) {
	if batchSize <= 0 {
		tag, err := s.pool.Exec(ctx, `DELETE FROM links WHERE expires_at <= now()`)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	}
	var deleted int64
	for {
		// DELETE に LIMIT は書けないので、消す行のidを副問い合わせで選ぶ（links_expires_at_idx を使う）。
		// 同時に2つ動くことはadvisory lock（cleanup.go）で防いでいるので、FOR UPDATE SKIP LOCKED は付けない
		tag, err := s.pool.Exec(ctx,
			`DELETE FROM links WHERE id IN (SELECT id FROM links WHERE expires_at <= now() LIMIT $1)`, batchSize)
		if err != nil {
			return deleted, err
		}
		deleted += tag.RowsAffected()
		if tag.RowsAffected() < int64(batchSize) {
			return deleted, nil
		}
	}
}
