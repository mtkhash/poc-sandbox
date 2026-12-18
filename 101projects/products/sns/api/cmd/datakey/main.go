// datakey は、利用者ごとの鍵（day60 ステップ3）の道具。ホストから DB の口（127.0.0.1:5436）に繋いで流す。
//
//	go run ./cmd/datakey backfill   # 暗号化の前に書いた行（平文の列）を、その人の鍵で暗号の列に移す（expand の後の写し）
//	go run ./cmd/datakey audit -user quit60g   # 戻した dump などの DB で、暗号の列を今の鍵で開けるかを数える
//	go run ./cmd/datakey plain      # backfill を戻す（暗号の列を開いて平文の列に書き戻す。鍵は残す）
//
// 接続先は -sns・-keys、KEK は環境変数 DATA_KEK（compose の既定と同じ値が既定）
package main

import (
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"sns-api/internal/adapter/keystore"
	"sns-api/internal/shared/datakey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("使い方: datakey backfill|audit [-sns URL] [-keys URL] [-user 名前]")
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	snsURL := fs.String("sns", "postgres://app:app@127.0.0.1:5436/sns", "sns の DB")
	keysURL := fs.String("keys", "postgres://sns_keys:sns_keys@127.0.0.1:5436/keys", "keys の DB")
	user := fs.String("user", "", "audit で分けて数える人の名前")
	match := fs.String("match", "", "backfill で移す人の名前（正規表現。空なら全員）")
	_ = fs.Parse(os.Args[2:])

	ctx := context.Background()
	kek, err := hex.DecodeString(envOr("DATA_KEK", "ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100"))
	if err != nil {
		log.Fatal(err)
	}
	sns, err := pgxpool.New(ctx, *snsURL)
	if err != nil {
		log.Fatal(err)
	}
	keysPool, err := pgxpool.New(ctx, *keysURL)
	if err != nil {
		log.Fatal(err)
	}
	kr, err := datakey.New(&keystore.Store{Pool: keysPool}, kek, time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	switch os.Args[1] {
	case "backfill":
		backfill(ctx, sns, kr, *match)
	case "plain":
		toPlain(ctx, sns, kr, *match)
	case "audit":
		audit(ctx, sns, kr, *user)
	default:
		log.Fatalf("知らない命令: %s", os.Args[1])
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// backfill は、1人ずつ、平文の列の値を暗号の列に移し、平文の列を空にする（1人1トランザクション）。何度流しても、移していない行だけを移す
func backfill(ctx context.Context, db *pgxpool.Pool, kr *datakey.Keyring, match string) {
	start := time.Now()
	rows, err := db.Query(ctx, `SELECT id FROM users u WHERE ($1 = '' OR name ~ $1)
		AND (display_name IS NOT NULL OR bio <> '' OR EXISTS (SELECT 1 FROM posts p WHERE p.author_id = u.id AND p.body IS NOT NULL))`, match)
	if err != nil {
		log.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		log.Fatal(err)
	}
	var users, posts int
	for _, id := range ids {
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var dn *string
			var bio string
			if err := tx.QueryRow(ctx, `SELECT display_name, bio FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&dn, &bio); err != nil {
				return err
			}
			if dn != nil {
				enc, err := kr.Seal(ctx, id, datakey.FieldDisplayName, *dn)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE users SET display_name = NULL, display_name_enc = $2 WHERE id = $1`, id, enc); err != nil {
					return err
				}
			}
			if bio != "" {
				enc, err := kr.Seal(ctx, id, datakey.FieldBio, bio)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE users SET bio = '', bio_enc = $2 WHERE id = $1`, id, enc); err != nil {
					return err
				}
			}
			prow, err := tx.Query(ctx, `SELECT id, body FROM posts WHERE author_id = $1 AND body IS NOT NULL FOR UPDATE`, id)
			if err != nil {
				return err
			}
			type pb struct {
				id   uuid.UUID
				body string
			}
			ps, err := pgx.CollectRows(prow, func(r pgx.CollectableRow) (pb, error) {
				var p pb
				return p, r.Scan(&p.id, &p.body)
			})
			if err != nil {
				return err
			}
			for _, p := range ps {
				enc, err := kr.Seal(ctx, id, datakey.FieldBody, p.body)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE posts SET body = NULL, body_enc = $2 WHERE id = $1`, p.id, enc); err != nil {
					return err
				}
			}
			posts += len(ps)
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
		users++
	}
	fmt.Printf("backfill\tusers=%d\tposts=%d\t%.1fs\n", users, posts, time.Since(start).Seconds())
}

// audit は、暗号の列を今の鍵で開けるかを、user の人とほかの人に分けて数える。平文の列のままの行も数える
func audit(ctx context.Context, db *pgxpool.Pool, kr *datakey.Keyring, user string) {
	type count struct{ plain, opened, failed int }
	cs := map[string]*count{}
	add := func(group, field string, plain bool, ok bool) {
		k := group + "\t" + field
		if cs[k] == nil {
			cs[k] = &count{}
		}
		switch {
		case plain:
			cs[k].plain++
		case ok:
			cs[k].opened++
		default:
			cs[k].failed++
		}
	}
	group := func(name string) string {
		if name == user {
			return user
		}
		return "ほかの人"
	}
	type row struct {
		id    uuid.UUID
		name  string
		field string
		plain bool
		enc   []byte
	}
	var rs []row
	collect := func(q, field string) {
		rows, err := db.Query(ctx, q)
		if err != nil {
			log.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			x := row{field: field}
			return x, r.Scan(&x.id, &x.name, &x.plain, &x.enc)
		})
		if err != nil {
			log.Fatal(err)
		}
		rs = append(rs, got...)
	}
	collect(`SELECT u.id, u.name, p.body IS NOT NULL, p.body_enc FROM posts p JOIN users u ON u.id = p.author_id`, datakey.FieldBody)
	collect(`SELECT id, name, display_name IS NOT NULL, display_name_enc FROM users`, datakey.FieldDisplayName)
	collect(`SELECT id, name, bio_enc IS NULL, bio_enc FROM users WHERE bio <> '' OR bio_enc IS NOT NULL`, datakey.FieldBio)
	ids := map[uuid.UUID]bool{}
	var list []uuid.UUID
	for _, r := range rs {
		if !ids[r.id] {
			ids[r.id] = true
			list = append(list, r.id)
		}
	}
	set, err := kr.Get(ctx, list...)
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range rs {
		ok := false
		if !r.plain {
			_, ok = set.Open(r.id, r.field, r.enc)
		}
		add(group(r.name), r.field, r.plain, ok)
	}
	fmt.Println("group\tfield\tplain\topened\tfailed")
	for k, c := range cs {
		fmt.Printf("%s\t%d\t%d\t%d\n", k, c.plain, c.opened, c.failed)
	}
}

// toPlain は、backfill の逆。開けた行だけを平文の列に戻す（開けない行＝鍵を消した人の行は、そのまま残す）
func toPlain(ctx context.Context, db *pgxpool.Pool, kr *datakey.Keyring, match string) {
	start := time.Now()
	rows, err := db.Query(ctx, `SELECT id FROM users u WHERE ($1 = '' OR name ~ $1)
		AND (display_name_enc IS NOT NULL OR bio_enc IS NOT NULL OR EXISTS (SELECT 1 FROM posts p WHERE p.author_id = u.id AND p.body_enc IS NOT NULL))`, match)
	if err != nil {
		log.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		log.Fatal(err)
	}
	var users, posts int
	for _, id := range ids {
		set, err := kr.Get(ctx, id)
		if err != nil {
			log.Fatal(err)
		}
		err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var dnEnc, bioEnc []byte
			if err := tx.QueryRow(ctx, `SELECT display_name_enc, bio_enc FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&dnEnc, &bioEnc); err != nil {
				return err
			}
			if v, ok := set.Open(id, datakey.FieldDisplayName, dnEnc); dnEnc != nil && ok {
				if _, err := tx.Exec(ctx, `UPDATE users SET display_name = $2, display_name_enc = NULL WHERE id = $1`, id, v); err != nil {
					return err
				}
			}
			if v, ok := set.Open(id, datakey.FieldBio, bioEnc); bioEnc != nil && ok {
				if _, err := tx.Exec(ctx, `UPDATE users SET bio = $2, bio_enc = NULL WHERE id = $1`, id, v); err != nil {
					return err
				}
			}
			prow, err := tx.Query(ctx, `SELECT id, body_enc FROM posts WHERE author_id = $1 AND body_enc IS NOT NULL FOR UPDATE`, id)
			if err != nil {
				return err
			}
			type pe struct {
				id  uuid.UUID
				enc []byte
			}
			ps, err := pgx.CollectRows(prow, func(r pgx.CollectableRow) (pe, error) {
				var p pe
				return p, r.Scan(&p.id, &p.enc)
			})
			if err != nil {
				return err
			}
			for _, p := range ps {
				v, ok := set.Open(id, datakey.FieldBody, p.enc)
				if !ok {
					continue
				}
				if _, err := tx.Exec(ctx, `UPDATE posts SET body = $2, body_enc = NULL WHERE id = $1`, p.id, v); err != nil {
					return err
				}
				posts++
			}
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
		users++
	}
	fmt.Printf("plain\tusers=%d\tposts=%d\t%.1fs\n", users, posts, time.Since(start).Seconds())
}
