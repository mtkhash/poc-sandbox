// Package s3 は、S3 互換のストレージ（手元では RustFS）への口（day55）。
// 署名には宛先のホスト名が入るので、ブラウザに渡す URL は「ブラウザから見えるホスト」で署名する。
// Go からの操作（バケツの準備など）はコンテナの間の名前で呼ぶので、クライアントを2つ持つ
package s3

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/social/internal/core/media"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type Config struct {
	Endpoint       string // Go から呼ぶ所（http://storage:9000）
	PublicEndpoint string // ブラウザから呼ぶ所（http://localhost:9100）。署名はこちらのホストで作る
	Region         string
	AccessKey      string
	SecretKey      string
	Incoming       string // 隔離の置き場所のバケツ。配らない
	AppOrigin      string // CORS で許す画面のオリジン
}

type Store struct {
	cfg     Config
	inside  *s3.Client
	presign *s3.PresignClient
}

func New(cfg Config) *Store {
	client := func(endpoint string) *s3.Client {
		return s3.New(s3.Options{
			Region:       cfg.Region,
			Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
			BaseEndpoint: aws.String(endpoint),
			UsePathStyle: true, // http://host/bucket/key の形（バケツ名をホスト名にしない）
		})
	}
	return &Store{cfg: cfg, inside: client(cfg.Endpoint), presign: s3.NewPresignClient(client(cfg.PublicEndpoint))}
}

func (s *Store) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (media.Signed, error) {
	r, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.cfg.Incoming, Key: &key, ContentType: &contentType, ContentLength: &size,
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return media.Signed{}, err
	}
	// 署名に入れたヘッダー（Host 以外）を、そのまま付けて送らせる
	h := map[string]string{}
	for k, v := range r.SignedHeader {
		if k != "Host" && len(v) > 0 {
			h[k] = v[0]
		}
	}
	return media.Signed{URL: r.URL, Headers: h}, nil
}

func (s *Store) PresignPost(ctx context.Context, key, contentType string, maxSize int64, ttl time.Duration) (media.Signed, error) {
	r, err := s.presign.PresignPostObject(ctx, &s3.PutObjectInput{Bucket: &s.cfg.Incoming, Key: &key}, func(o *s3.PresignPostOptions) {
		o.Expires = ttl
		o.Conditions = []any{
			[]any{"content-length-range", 1, maxSize},
			[]any{"eq", "$Content-Type", contentType},
		}
	})
	if err != nil {
		return media.Signed{}, err
	}
	r.Values["Content-Type"] = contentType
	return media.Signed{URL: r.URL, Fields: r.Values}, nil
}

// Setup は、バケツ・CORS・期限で消す決まりを用意する（手元だけ。STORAGE_SETUP=1 の時に起動で呼ぶ）。
// 本番ではインフラの設定（Terraform など）で持ち、アプリには作る権限を持たせない
func (s *Store) Setup(ctx context.Context) error {
	_, err := s.inside.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.cfg.Incoming})
	var owned *types.BucketAlreadyOwnedByYou
	var exists *types.BucketAlreadyExists
	if err != nil && !errors.As(err, &owned) && !errors.As(err, &exists) {
		return err
	}
	// ブラウザは画面（:8100）と別のオリジン（:9100）へ送るので、CORS で画面のオリジンだけを許す
	_, err = s.inside.PutBucketCors(ctx, &s3.PutBucketCorsInput{Bucket: &s.cfg.Incoming, CORSConfiguration: &types.CORSConfiguration{
		CORSRules: []types.CORSRule{{
			AllowedOrigins: []string{s.cfg.AppOrigin},
			AllowedMethods: []string{"PUT", "POST"},
			AllowedHeaders: []string{"*"},
			MaxAgeSeconds:  aws.Int32(600),
		}},
	}})
	if err != nil {
		return errors.New("CORS: " + err.Error())
	}
	// 隔離の置き場所は1日で消す（確かめずに残ったものを溜めない）
	_, err = s.inside.PutBucketLifecycleConfiguration(ctx, &s3.PutBucketLifecycleConfigurationInput{Bucket: &s.cfg.Incoming,
		LifecycleConfiguration: &types.BucketLifecycleConfiguration{Rules: []types.LifecycleRule{{
			ID: aws.String("incoming-1d"), Status: types.ExpirationStatusEnabled,
			Filter:     &types.LifecycleRuleFilter{Prefix: aws.String("")},
			Expiration: &types.LifecycleExpiration{Days: aws.Int32(1)},
		}}},
	})
	if err != nil {
		return errors.New("lifecycle: " + err.Error())
	}
	return nil
}
