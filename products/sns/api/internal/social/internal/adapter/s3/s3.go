// Package s3 は、S3 互換のストレージ（手元では RustFS）への口（day55）。
// 署名には宛先のホスト名が入るので、ブラウザに渡す URL は「ブラウザから見えるホスト」で署名する。
// Go からの操作（バケツの準備など）はコンテナの間の名前で呼ぶので、クライアントを2つ持つ
package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"sns-api/internal/social/internal/core/media"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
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
	Media          string // 確かめて書き直した物だけを置くバケツ（ステップ2・3）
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

// PresignGet は、公開の置き場所の key を読める URL（ステップ6）。署名の時刻 at を呼ぶ側が決められるように、
// SDK の PresignGetObject（署名の時刻は今の時刻で固定）ではなく、署名の部品（v4.Signer）を直に使う。
// 同じ at・ttl なら同じ URL になるので、ブラウザのキャッシュが効く。キャッシュの長さは、S3 の応答の
// Cache-Control を上書きする response-cache-control で決める（RustFS は既定で Cache-Control を付けない）
func (s *Store) PresignGet(ctx context.Context, key string, at time.Time, ttl time.Duration) (string, error) {
	u, err := url.Parse(s.cfg.PublicEndpoint + "/" + s.cfg.Media + "/" + key)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("X-Amz-Expires", strconv.Itoa(int(ttl.Seconds())))
	// 署名に入るので、URL ごとに決まった値にする。期限が切れた後にブラウザが手元から出すのは、もう読めた画像なのでかまわない
	q.Set("response-cache-control", "private, max-age="+strconv.Itoa(int(ttl.Seconds())))
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	creds, err := s.inside.Options().Credentials.Retrieve(ctx)
	if err != nil {
		return "", err
	}
	signed, _, err := v4.NewSigner().PresignHTTP(ctx, creds, req, "UNSIGNED-PAYLOAD", "s3", s.cfg.Region, at)
	return signed, err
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

// status は、ストレージの応答の状態コード（応答がなければ 0）
func status(err error) int {
	var re *awshttp.ResponseError
	if errors.As(err, &re) {
		return re.HTTPStatusCode()
	}
	return 0
}

func (s *Store) Stat(ctx context.Context, key string) (media.Object, error) {
	o, err := s.inside.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.cfg.Incoming, Key: &key})
	if status(err) == http.StatusNotFound {
		return media.Object{}, media.ErrNotUploaded
	}
	if err != nil {
		return media.Object{}, err
	}
	return media.Object{Size: aws.ToInt64(o.ContentLength), ETag: aws.ToString(o.ETag)}, nil
}

func (s *Store) ReadHead(ctx context.Context, key, etag string, n int64) ([]byte, error) {
	o, err := s.inside.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.cfg.Incoming, Key: &key, IfMatch: &etag, Range: aws.String(fmt.Sprintf("bytes=0-%d", n-1))})
	if status(err) == http.StatusPreconditionFailed {
		return nil, media.ErrChanged
	}
	if err != nil {
		return nil, err
	}
	defer o.Body.Close()
	b, err := io.ReadAll(io.LimitReader(o.Body, n))
	slog.InfoContext(ctx, "storage read", "key", key, "bytes", len(b)) // 読んだ量（ステップ2で、全部を読んでいないことを見る）
	return b, err
}

func (s *Store) Read(ctx context.Context, key, etag string, max int64) ([]byte, error) {
	in := &s3.GetObjectInput{Bucket: &s.cfg.Incoming, Key: &key}
	if etag != "" {
		in.IfMatch = &etag
	}
	o, err := s.inside.GetObject(ctx, in)
	if status(err) == http.StatusPreconditionFailed {
		return nil, media.ErrChanged
	}
	if err != nil {
		return nil, err
	}
	defer o.Body.Close()
	return io.ReadAll(io.LimitReader(o.Body, max))
}

func (s *Store) PutMedia(ctx context.Context, key, contentType string, data []byte) error {
	_, err := s.inside.PutObject(ctx, &s3.PutObjectInput{Bucket: &s.cfg.Media, Key: &key, ContentType: &contentType, Body: bytes.NewReader(data)})
	return err
}

func (s *Store) Discard(ctx context.Context, key string) error {
	_, err := s.inside.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.cfg.Incoming, Key: &key})
	return err
}

func (s *Store) DeleteMedia(ctx context.Context, key string) error {
	_, err := s.inside.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.cfg.Media, Key: &key})
	return err
}

// Setup は、バケツ・CORS・期限で消す決まりを用意する（手元だけ。STORAGE_SETUP=1 の時に起動で呼ぶ）。
// 本番ではインフラの設定（Terraform など）で持ち、アプリには作る権限を持たせない
func (s *Store) Setup(ctx context.Context) error {
	for _, b := range []string{s.cfg.Incoming, s.cfg.Media} {
		_, err := s.inside.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &b})
		var owned *types.BucketAlreadyOwnedByYou
		var exists *types.BucketAlreadyExists
		if err != nil && !errors.As(err, &owned) && !errors.As(err, &exists) {
			return err
		}
	}
	// ブラウザは画面（:8100）と別のオリジン（:9100）へ送るので、CORS で画面のオリジンだけを許す
	_, err := s.inside.PutBucketCors(ctx, &s3.PutBucketCorsInput{Bucket: &s.cfg.Incoming, CORSConfiguration: &types.CORSConfiguration{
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
