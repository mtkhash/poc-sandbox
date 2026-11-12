package main

import (
	"time"

	"github.com/redis/go-redis/v9"
)

// newNoticeRedis は、知らせを台をまたいで配る Redis（day56 ステップ4）。url が空なら nil。
// 止まっている時に、いいねを長く待たせないよう、つなぐ・読み書きを timeout で縛る（day34 の回数のバケツと同じ）
func newNoticeRedis(url string, timeout time.Duration) (*redis.Client, error) {
	if url == "" {
		return nil, nil
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = timeout, timeout, timeout
	opt.MaxRetries = -1
	return redis.NewClient(opt), nil
}
