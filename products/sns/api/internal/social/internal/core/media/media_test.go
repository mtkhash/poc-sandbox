package media_test

import (
	"testing"

	"sns-api/internal/social/internal/core/media"
)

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
