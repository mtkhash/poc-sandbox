#!/usr/bin/perl
# CGIの掲示板。モジュールを使わずに、リクエストを読み、HTMLを組み立てる。
use strict;
use warnings;
use utf8;                                   # このファイルの中の日本語を文字として扱う
use POSIX qw(strftime);

binmode STDOUT, ':encoding(UTF-8)';         # 出力は UTF-8 のバイト列にする

my $DATA_FILE = '/usr/local/apache2/data/bbs.tsv';

# 日時は日本時間で表示する（コンテナはUTC。Apacheは環境変数を絞って渡すので、スクリプトの中で決める）
$ENV{TZ} = 'JST-9';
POSIX::tzset();

# ファイルの1行 = 1投稿: ID <TAB> 投稿した日時（UNIX時間） <TAB> 名前 <TAB> 本文 <TAB> 削除キー
# 本文の中の \ ・改行・タブは \\ ・\n ・\t に置き換えて保存してある（1行1投稿を崩さないため）
sub unescape_field {
    my ($s) = @_;
    $s =~ s/\\(\\|n|t)/$1 eq 'n' ? "\n" : $1 eq 't' ? "\t" : "\\"/ge;
    return $s;
}

# HTMLとして解釈されないようにする。DBの値をそのまま出すと、投稿に書かれた <script> が動く（XSS）
sub escape_html {
    my ($s) = @_;
    $s =~ s/&/&amp;/g;
    $s =~ s/</&lt;/g;
    $s =~ s/>/&gt;/g;
    $s =~ s/"/&quot;/g;
    $s =~ s/'/&#39;/g;
    return $s;
}

sub read_posts {
    my @posts;
    open(my $fh, '<:encoding(UTF-8)', $DATA_FILE) or return @posts;   # まだファイルがない時は0件
    while (my $line = <$fh>) {
        chomp $line;
        my ($id, $time, $name, $body) = split /\t/, $line, -1;
        next unless defined $body;                                     # 壊れた行は飛ばす
        push @posts, { id => $id, time => $time, name => unescape_field($name), body => unescape_field($body) };
    }
    close $fh;
    return reverse @posts;                                             # ファイルは古い順に追記されるので、逆にして新しい順
}

my @posts = read_posts();

print "Content-Type: text/html; charset=UTF-8\r\n";
print "\r\n";

print <<'HTML';
<!DOCTYPE html>
<html lang="ja">
<head><meta charset="UTF-8"><title>CGI掲示板</title></head>
<body>
<h1>CGI掲示板</h1>
<form method="post" action="bbs.cgi">
  <p>名前 <input name="name" maxlength="30"></p>
  <p><textarea name="body" rows="4" cols="60" maxlength="500"></textarea></p>
  <p>削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">投稿する</button></p>
</form>
<hr>
HTML

printf "<p>%d件</p>\n", scalar @posts;
for my $p (@posts) {
    my $body = escape_html($p->{body});
    $body =~ s/\n/<br>\n/g;                                            # 改行は、エスケープした後で <br> にする
    printf qq{<div id="post-%s">\n<p><b>%s</b>　%s　No.%s</p>\n<p>%s</p>\n</div>\n<hr>\n},
        escape_html($p->{id}), escape_html($p->{name}),
        strftime('%Y-%m-%d %H:%M:%S', localtime $p->{time}), escape_html($p->{id}), $body;
}

print "</body>\n</html>\n";
