#!/usr/bin/perl
# CGIの仕組みを見るためのスクリプト。Apacheから渡された環境変数と標準入力を、そのまま返す。
use strict;
use warnings;

# レスポンスは「ヘッダー → 空行 → 本文」を標準出力に書くだけ。Status を書かなければ 200 になる
print "Content-Type: text/plain; charset=UTF-8\r\n";
print "\r\n";

print "このプロセスのID（PID）: $$\n\n";

print "--- 環境変数\n";
for my $name (sort keys %ENV) {
    print "$name=$ENV{$name}\n";
}

# POST の本文は標準入力に来る。長さは CONTENT_LENGTH に入っている
my $body = '';
if ($ENV{CONTENT_LENGTH}) {
    read(STDIN, $body, $ENV{CONTENT_LENGTH});
}
print "\n--- 標準入力（POSTの本文）\n$body\n";
