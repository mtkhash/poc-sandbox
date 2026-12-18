// ステップ4: Redis の SET NX PX で「同じ仕事は1台だけ」を組み、持ち主が止まった時に二重に動くかを見る。
// 止める: 自分に SIGSTOP を送り、外（run.sh）から SIGCONT で起こす（GC の長い停止の代わり）。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

const (
	dsn1 = "postgres://postgres:pass@localhost:55431/bank"
	key  = "lock:job"
)

var (
	ctx   = context.Background()
	start time.Time
	name  = flag.String("name", "w1", "worker の名前")
)

// 値が自分の ID の時だけ消す
var safeDel = redis.NewScript(`if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) else return 0 end`)

func logf(format string, a ...any) {
	fmt.Printf("t=%4.1fs %s: %s\n", time.Since(start).Seconds(), *name, fmt.Sprintf(format, a...))
}

func main() {
	ttl := flag.Duration("ttl", 2*time.Second, "ロックの期限")
	work := flag.Duration("work", 300*time.Millisecond, "仕事の時間")
	stop := flag.Bool("stop", false, "ロックを取った後に自分を止める")
	check := flag.Bool("check", false, "書く直前に GET でまだ自分のものか確かめる（確かめた後に止まる）")
	unlock := flag.String("unlock", "naive", "naive: DEL / safe: 値が自分の時だけ消す")
	flag.Parse()
	ms, _ := strconv.ParseInt(os.Getenv("START_MS"), 10, 64)
	start = time.UnixMilli(ms)

	rdb := redis.NewClient(&redis.Options{Addr: "localhost:56379"})
	db, err := pgx.Connect(ctx, dsn1)
	if err != nil {
		log.Fatal(err)
	}
	if flag.Arg(0) == "reset" {
		rdb.Del(ctx, key)
		_, err := db.Exec(ctx, `DROP TABLE IF EXISTS jobs; CREATE TABLE jobs(id serial, worker text, holder_ok bool, at timestamptz DEFAULT clock_timestamp())`)
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	id := fmt.Sprintf("%s-%d", *name, os.Getpid())
	for {
		ok, err := rdb.SetNX(ctx, key, id, *ttl).Result()
		if err != nil {
			log.Fatal(err)
		}
		if ok {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	logf("ロックを取った（期限 %v）", *ttl)

	if *check {
		v, _ := rdb.Get(ctx, key).Result()
		logf("GET で確かめた: 持ち主=%s（自分=%v）", v, v == id)
	}
	if *stop {
		logf("止まる（SIGSTOP）")
		syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		v, _ := rdb.Get(ctx, key).Result()
		logf("動き出した。今の持ち主=%q", v)
	}
	time.Sleep(*work)
	// 記録用: 書く時点で Redis の持ち主が自分だったか（仕事の判断には使っていない）
	holder, _ := rdb.Get(ctx, key).Result()
	if _, err := db.Exec(ctx, `INSERT INTO jobs(worker, holder_ok) VALUES ($1, $2)`, *name, holder == id); err != nil {
		log.Fatal(err)
	}
	logf("書いた（この時の持ち主=%q）", holder)

	var n int64
	if *unlock == "safe" {
		n, _ = safeDel.Run(ctx, rdb, []string{key}, id).Int64()
	} else {
		n, _ = rdb.Del(ctx, key).Result()
	}
	logf("ロックを外した（%s、消した数=%d）", *unlock, n)
}
