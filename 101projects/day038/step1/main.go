// 中間の値を順に出す（説明用）: go run . [UNIX時刻]
package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	secret := []byte("12345678901234567890")
	unix := time.Now().Unix()
	if len(os.Args) > 1 {
		unix, _ = strconv.ParseInt(os.Args[1], 10, 64)
	}
	counter := uint64(unix / 30)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	fmt.Printf("unix=%d  counter=unix/30=%d  msg=%s\n", unix, counter, hex.EncodeToString(msg[:]))
	fmt.Printf("HMAC-SHA1=%s\n", hex.EncodeToString(sum))
	fmt.Printf("offset=%d(末尾の下位4ビット)  4バイト=%s  31ビット=%d\n", off, hex.EncodeToString(sum[off:off+4]), code)
	fmt.Printf("6桁=%06d  (%d %% 10^6)\n", code%1_000_000, code)
	fmt.Printf("残り %d 秒で次のコード\n", 30-unix%30)
}
