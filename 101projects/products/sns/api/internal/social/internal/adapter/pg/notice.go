package pg

import (
	"context"
	"encoding/json"

	"sns-api/internal/social/internal/core/notice"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Notices は、利用者宛ての知らせの表（day56 ステップ2）
type Notices struct{ Pool *pgxpool.Pool }

// Insert は、1件を書いて、その番号を返す
func (n *Notices) Insert(ctx context.Context, to uuid.UUID, ev notice.Event) (int64, error) {
	data, err := json.Marshal(ev.Data)
	if err != nil {
		return 0, err
	}
	var id int64
	err = n.Pool.QueryRow(ctx, `INSERT INTO notifications (user_id, type, data) VALUES ($1, $2, $3) RETURNING id`, to, ev.Type, data).Scan(&id)
	return id, err
}

// Since は、user 宛ての after より後の分を、番号の順に limit 件まで返す。Data は JSON のまま（json.RawMessage）
func (n *Notices) Since(ctx context.Context, user uuid.UUID, after int64, limit int) ([]notice.Event, error) {
	rows, err := n.Pool.Query(ctx, `SELECT id, type, data FROM notifications WHERE user_id = $1 AND id > $2 ORDER BY id LIMIT $3`, user, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notice.Event
	for rows.Next() {
		var ev notice.Event
		var data []byte
		if err := rows.Scan(&ev.ID, &ev.Type, &data); err != nil {
			return nil, err
		}
		ev.Data = json.RawMessage(data)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// Last は、user 宛ての最大の番号（なければ 0。day56 ステップ3）
func (n *Notices) Last(ctx context.Context, user uuid.UUID) (int64, error) {
	var id int64
	err := n.Pool.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM notifications WHERE user_id = $1`, user).Scan(&id)
	return id, err
}
