// ステップ5: フェンシングトークン。ロックを取るたびに増える番号を書き込みに添え、
// PostgreSQL が「これまでの最大」より小さい番号を断る。番号は etcd の revision か Redis の INCR。
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

const (
	dsn1    = "postgres://postgres:pass@localhost:55431/bank"
	etcdURL = "http://localhost:52379"
	key     = "lock/job"
)

var (
	ctx   = context.Background()
	start time.Time
	name  = flag.String("name", "w1", "worker の名前")
	rdb   = redis.NewClient(&redis.Options{Addr: "localhost:56379"})
)

// Redis: ロックを取れた時だけ番号を出す。SET NX と INCR の間に割り込まれないよう1本にする
var redisAcquire = redis.NewScript(`
if redis.call("SET", KEYS[1], ARGV[1], "NX", "PX", ARGV[2]) then
  return redis.call("INCR", KEYS[2])
end
return 0`)

var redisRelease = redis.NewScript(`if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) else return 0 end`)

func logf(format string, a ...any) {
	fmt.Printf("t=%4.1fs %s: %s\n", time.Since(start).Seconds(), *name, fmt.Sprintf(format, a...))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// etcd の HTTP の口（grpc-gateway）を呼ぶ
func etcd(path string, req any) map[string]any {
	b, _ := json.Marshal(req)
	resp, err := http.Post(etcdURL+path, "application/json", bytes.NewReader(b))
	must(err)
	defer resp.Body.Close()
	var out map[string]any
	must(json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

type lock interface {
	try() (token int64, ok bool)
	release()
}

// etcd: lease を取り、「鍵がまだない」時だけ lease 付きで置く。置いた revision が番号
type etcdLock struct {
	ttl     time.Duration
	leaseID string
	stop    chan struct{}
}

func (l *etcdLock) try() (int64, bool) {
	if l.leaseID == "" {
		g := etcd("/v3/lease/grant", map[string]any{"TTL": int(l.ttl.Seconds())})
		l.leaseID = g["ID"].(string)
	}
	r := etcd("/v3/kv/txn", map[string]any{
		"compare": []any{map[string]any{"key": b64(key), "target": "CREATE", "create_revision": "0"}},
		"success": []any{map[string]any{"request_put": map[string]any{"key": b64(key), "value": b64(*name), "lease": l.leaseID}}},
	})
	if r["succeeded"] != true {
		return 0, false
	}
	rev, _ := strconv.ParseInt(r["header"].(map[string]any)["revision"].(string), 10, 64)
	// keepalive: 期限の 1/3 ごとに延ばす。プロセスが止まればこれも止まる
	l.stop = make(chan struct{})
	go func() {
		t := time.NewTicker(l.ttl / 3)
		for {
			select {
			case <-l.stop:
				return
			case <-t.C:
				etcd("/v3/lease/keepalive", map[string]any{"ID": l.leaseID})
			}
		}
	}()
	return rev, true
}

func (l *etcdLock) release() {
	close(l.stop)
	r := etcd("/v3/lease/revoke", map[string]any{"ID": l.leaseID})
	if msg, ok := r["message"]; ok {
		logf("lease を返す: %v", msg)
	}
}

type redisLock struct {
	ttl time.Duration
	id  string
}

func (l *redisLock) try() (int64, bool) {
	n, err := redisAcquire.Run(ctx, rdb, []string{"lock:job", "lock:job:token"}, l.id, l.ttl.Milliseconds()).Int64()
	must(err)
	return n, n > 0
}

func (l *redisLock) release() {
	redisRelease.Run(ctx, rdb, []string{"lock:job"}, l.id)
}

// 書き込み先: 番号が今までの最大より大きい時だけ書く。確認と書き込みを1つのトランザクションで
func write(db *pgx.Conn, token int64, fence bool) (bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if fence {
		// 同じ番号は通す（取った時に自分で知らせた番号）。小さい番号だけ断る
		tag, err := tx.Exec(ctx, `UPDATE fence SET token = $1 WHERE name = 'job' AND token <= $1`, token)
		if err != nil {
			return false, err
		}
		if tag.RowsAffected() == 0 {
			return false, nil
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO jobs(worker, token) VALUES ($1, $2)`, *name, token); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func main() {
	ttl := flag.Duration("ttl", 2*time.Second, "ロックの期限")
	work := flag.Duration("work", 300*time.Millisecond, "仕事の時間")
	stop := flag.Bool("stop", false, "ロックを取った後に自分を止める")
	kind := flag.String("lock", "etcd", "etcd / redis")
	fence := flag.Bool("fence", true, "書き込み先で番号を確かめる")
	claim := flag.Bool("claim", false, "ロックを取ったらすぐ、番号を書き込み先に知らせる")
	n := flag.Int("n", 1000, "bench の回数")
	flag.Parse()
	ms, _ := strconv.ParseInt(os.Getenv("START_MS"), 10, 64)
	start = time.UnixMilli(ms)
	db, err := pgx.Connect(ctx, dsn1)
	must(err)

	switch flag.Arg(0) {
	case "reset":
		rdb.Del(ctx, "lock:job")
		etcd("/v3/kv/deleterange", map[string]any{"key": b64(key)})
		_, err := db.Exec(ctx, `DROP TABLE IF EXISTS jobs, fence;
			CREATE TABLE jobs(id serial, worker text, token bigint);
			CREATE TABLE fence(name text PRIMARY KEY, token bigint NOT NULL);
			INSERT INTO fence VALUES ('job', 0)`)
		must(err)
		return
	case "bench":
		bench(db, *n)
		return
	}

	var l lock
	if *kind == "redis" {
		l = &redisLock{ttl: *ttl, id: fmt.Sprintf("%s-%d", *name, os.Getpid())}
	} else {
		l = &etcdLock{ttl: *ttl}
	}
	var token int64
	for {
		var ok bool
		if token, ok = l.try(); ok {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	logf("ロックを取った（%s、番号=%d、期限 %v）", *kind, token, *ttl)
	if *claim {
		// 仕事の前に最大の番号を上げておく。これより古い番号の書き込みは、この時点から断られる
		tag, err := db.Exec(ctx, `UPDATE fence SET token = $1 WHERE name = 'job' AND token < $1`, token)
		must(err)
		logf("番号 %d を書き込み先に知らせた（%d 行）", token, tag.RowsAffected())
	}
	if *stop {
		logf("止まる（SIGSTOP）")
		syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		logf("動き出した")
	}
	time.Sleep(*work)
	ok, err := write(db, token, *fence)
	must(err)
	if ok {
		logf("書いた（番号=%d）", token)
	} else {
		logf("断られた（番号=%d は古い）", token)
	}
	l.release()
}

// 番号の確認の手間: 書き込みだけ / 確認 ＋ 書き込み を1トランザクションで
func bench(db *pgx.Conn, n int) {
	for _, fence := range []bool{false, true} {
		var d []time.Duration
		for i := 0; i < n; i++ {
			t0 := time.Now()
			_, err := write(db, int64(1_000_000+i), fence)
			must(err)
			d = append(d, time.Since(t0))
		}
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		fmt.Printf("fence=%v n=%d 中央値 %v\n", fence, n, d[n/2].Round(time.Microsecond))
	}
}
