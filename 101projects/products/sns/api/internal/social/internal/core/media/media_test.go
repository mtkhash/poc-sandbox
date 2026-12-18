package media_test

import (
	"context"
	"errors"
	"testing"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/media"

	"github.com/google/uuid"
)

// oneUpload は、1行だけの表。Complete が使わない口は埋め込んだ nil のまま（呼べば落ちる）
type oneUpload struct {
	media.Uploads
	r media.Record
}

func (f oneUpload) Get(context.Context, uuid.UUID) (media.Record, error) { return f.r, nil }

// 他人の画像は、確かめ終わっていても「ない」と同じ答えにする（種類・寸法・あることを教えない。day91 ステップ5）
func TestCompleteIsOnlyForTheOwner(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	r := media.Record{ID: uuid.New(), Owner: alice, State: "ready", ContentType: "image/png", Size: 10, Width: 3, Height: 2}
	s := &media.Service{Uploads: oneUpload{r: r}}
	if m, err := s.Complete(context.Background(), caller.Caller{ID: alice}, r.ID); err != nil || m.Width != 3 {
		t.Errorf("持ち主: %+v %v", m, err)
	}
	if m, err := s.Complete(context.Background(), caller.Caller{ID: bob}, r.ID); !errors.Is(err, media.ErrNotFound) || m != (media.Media{}) {
		t.Errorf("他人: %+v %v", m, err)
	}
}

// 種類は先頭のバイトだけで決める（day55 ステップ2）。名乗った値は見ない
func TestSniff(t *testing.T) {
	cases := []struct {
		name string
		head string
		want string
	}{
		{"jpeg", "\xff\xd8\xff\xe0", "image/jpeg"},
		{"png", "\x89PNG\r\n\x1a\n....", "image/png"},
		{"webp", "RIFF\x24\x00\x00\x00WEBPVP8 ", "image/webp"},
		{"webp の見分けに要るちょうど 12 バイト（day91 ステップ4）", "RIFF\x24\x00\x00\x00WEBP", "image/webp"},
		{"1 バイト足りない", "RIFF\x24\x00\x00\x00WEB", ""},
		{"riff だが webp でない（wav）", "RIFF\x24\x00\x00\x00WAVEfmt ", ""},
		{"html", "<html><script>", ""},
		{"svg", "<svg xmlns=", ""},
		{"gif（受け付けない）", "GIF89a", ""},
		{"短すぎる", "\xff\xd8", ""},
	}
	for _, c := range cases {
		if got := media.Sniff([]byte(c.head)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
