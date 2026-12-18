#!/usr/bin/perl
# CGIの掲示板。モジュールを使わずに、リクエストを読み、HTMLを組み立てる。
use strict;
use warnings;
use utf8;                                   # このファイルの中の日本語を文字として扱う
use POSIX qw(strftime);
use Encode qw(decode encode);
use Fcntl qw(:flock);

binmode STDOUT, ':encoding(UTF-8)';         # 出力は UTF-8 のバイト列にする

my $DATA_FILE = '/usr/local/apache2/data/bbs.tsv';
my $LOCK_FILE = '/usr/local/apache2/data/bbs.lock';

# ファイルのロック。CGIはリクエストごとに別のプロセスなので、同じファイルを同時に読み書きしうる。
# 書く時は LOCK_EX（ほかの誰も読み書きできない）、読む時は LOCK_SH（読む人同士は同時でよいが、書く人は待つ）。
# ロックはファイルを閉じる（プロセスが終わる）と外れる。データとは別のファイルをロックの目印にする
sub lock {
    my ($mode) = @_;
    open(my $lock, '>>', $LOCK_FILE) or die "ロックのファイルを開けません: $!";
    flock($lock, $mode) or die "ロックできません: $!";
    return $lock;
}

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

# HTMLとして解釈されないようにする。ファイルの値をそのまま出すと、投稿に書かれた <script> が動く（XSS）
sub escape_html {
    my ($s) = @_;
    $s =~ s/&/&amp;/g;
    $s =~ s/</&lt;/g;
    $s =~ s/>/&gt;/g;
    $s =~ s/"/&quot;/g;
    $s =~ s/'/&#39;/g;
    return $s;
}

# 保存する時は逆に、\ ・改行・タブを \\ ・\n ・\t にする。改行は CRLF（フォームの textarea はこれで送る）も LF にそろえる
sub escape_field {
    my ($s) = @_;
    $s =~ s/\r\n?/\n/g;
    $s =~ s/\\/\\\\/g;
    $s =~ s/\n/\\n/g;
    $s =~ s/\t/\\t/g;
    return $s;
}

sub read_posts {
    my @posts;
    open(my $fh, '<:encoding(UTF-8)', $DATA_FILE) or return @posts;   # まだファイルがない時は0件
    while (my $line = <$fh>) {
        chomp $line;
        my ($id, $time, $name, $body, $key) = split /\t/, $line, -1;
        next unless defined $body;                                     # 壊れた行は飛ばす
        push @posts, { id => $id, time => $time, name => unescape_field($name), body => unescape_field($body),
                       key => unescape_field($key // '') };
    }
    close $fh;
    return reverse @posts;                                             # ファイルは古い順に追記されるので、逆にして新しい順
}

# ファイルを丸ごと書き直す（削除の時）。途中で失敗してもデータのファイルが壊れないように、
# 別のファイルに全部書いてから、rename で入れ替える（rename は同じファイルシステムの中なら一瞬で入れ替わる）
sub write_posts {
    my @posts = reverse @_;                                            # 新しい順で受け取り、古い順で書く
    my $tmp = "$DATA_FILE.tmp";
    open(my $fh, '>:encoding(UTF-8)', $tmp) or die "書き込めません: $!";
    for my $p (@posts) {
        print $fh join("\t", $p->{id}, $p->{time}, map { escape_field($_) } @$p{qw(name body key)}), "\n";
    }
    close $fh or die "書き込めません: $!";
    rename $tmp, $DATA_FILE or die "入れ替えられません: $!";
}

# 削除キーはハッシュにして保存する（ファイルが漏れても、キーそのものは分からないように）。
# crypt の $6$ はソルト付きのSHA-512。ソルトは投稿ごとに乱数で作る（同じキーでも別のハッシュになる）。
# 当時よく使われた crypt（DES、ソルト2文字）は9文字目から先を捨てる（password と password123 が同じになる）ので使わない。
# 今なら bcrypt・Argon2 を使うが、Perlの標準にはない
sub hash_key {
    my ($key) = @_;
    return '' if $key eq '';                                           # キーなし = 消せない投稿
    open(my $rnd, '<:raw', '/dev/urandom') or die "乱数を読めません: $!";
    read($rnd, my $bytes, 16);
    close $rnd;
    my @chars = ('.', '/', 0 .. 9, 'A' .. 'Z', 'a' .. 'z');
    my $salt = join '', map { $chars[ord($_) % 64] } split //, $bytes;
    return crypt(encode('UTF-8', $key), "\$6\$$salt\$");                # crypt はバイトを受け取るので、文字をUTF-8のバイトにする
}

sub check_key {
    my ($stored, $input) = @_;
    return 0 if $stored eq '';
    # ハッシュにする前に保存した古い投稿は、平文のまま比べる（保存の形を途中で変えた時の移行）
    return $stored eq $input unless $stored =~ /\A\$6\$/;
    return crypt(encode('UTF-8', $input), $stored) eq $stored;        # 保存したハッシュの中のソルトで、入力をハッシュにして比べる
}

# application/x-www-form-urlencoded を自分で分ける: name=mtkhash&body=%E3%81%93...+world
#   & で項目に、= で名前と値に分け、+ を空白に、%XX を元のバイトに戻してから、UTF-8 の文字にする
sub parse_form {
    my ($raw) = @_;
    my %form;
    for my $pair (split /&/, $raw) {
        my ($k, $v) = split /=/, $pair, 2;
        $v //= '';
        for ($k, $v) {
            tr/+/ /;
            s/%([0-9A-Fa-f]{2})/chr(hex $1)/ge;
            $_ = decode('UTF-8', $_);          # 正しくないUTF-8は置き換え文字（U+FFFD）になる
        }
        $form{$k} = $v;
    }
    return %form;
}

# エラーの画面。CGIでは状態コードも Status: ヘッダーで自分で書く（書かなければ200）
sub error_page {
    my ($status, $title, @messages) = @_;
    print "Status: $status\r\n";
    print "Content-Type: text/html; charset=UTF-8\r\n\r\n";
    print "<!DOCTYPE html>\n<html lang=\"ja\"><head><meta charset=\"UTF-8\"><title>エラー</title></head><body>\n";
    print "<h1>", escape_html($title), "</h1>\n<ul>\n";
    print "<li>", escape_html($_), "</li>\n" for @messages;
    print "</ul>\n<p><a href=\"bbs.cgi\">戻る</a></p>\n</body></html>\n";
    exit;
}

my $MAX_BODY_BYTES = 10_000;

if (($ENV{REQUEST_METHOD} // 'GET') eq 'POST') {
    # CSRF: 別のサイトのページから、利用者のブラウザを使って送らせる攻撃。ブラウザはPOSTに、送ったページの
    # オリジン（http://localhost:8080 など）を Origin ヘッダーで付けるので、自分のサイト以外からなら断る。
    # Origin がない時（curl・古いブラウザ）は通す。当時の定番はフォームに埋めるトークンだが、
    # トークンを覚えておく場所（セッション）が要り、リクエストごとに終わるCGIにはない
    my $self_origin = ($ENV{REQUEST_SCHEME} // 'http') . '://' . ($ENV{HTTP_HOST} // '');
    if (defined $ENV{HTTP_ORIGIN} && $ENV{HTTP_ORIGIN} ne $self_origin) {
        error_page('403 Forbidden', '受け付けられません', 'ほかのサイトからの送信は受け付けません');
    }

    # 読む前に大きさを確かめる（CONTENT_LENGTH を信じて読むと、大きな本文でメモリを使い切れる）
    my $length = $ENV{CONTENT_LENGTH} // 0;
    error_page('413 Content Too Large', '投稿できませんでした', '本文が大きすぎます') if $length > $MAX_BODY_BYTES;
    read(STDIN, my $raw, $length);
    my %form = parse_form($raw // '');

    # 削除のフォーム（action=delete）。記事No.と削除キーが合えば、その投稿を消す
    if (($form{action} // '') eq 'delete') {
        my $id  = $form{id} // '';
        my $key = $form{delete_key} // '';
        error_page('400 Bad Request', '削除できませんでした', '記事No.を数字で入れてください') unless $id =~ /\A[0-9]+\z/;

        my $lock = lock(LOCK_EX);                    # 読んでから書き直すまで、ほかの投稿・削除を待たせる
        my @all = read_posts();
        my @targets = grep { $_->{id} eq $id } @all;
        error_page('404 Not Found', '削除できませんでした', "No.$id はありません") unless @targets;
        # 削除キーが空の投稿は消せない。キーが合わない時も、どちらの理由かは言い分けない
        my @matched = grep { check_key($_->{key}, $key) } @targets;
        error_page('403 Forbidden', '削除できませんでした', '削除キーが違います') unless @matched;
        my %remove = map { ("$_" => 1) } @matched;   # 同じIDが2つある時（ステップ4の72）は、キーが合った方だけを消す
        write_posts(grep { !$remove{"$_"} } @all);
        close $lock;

        print "Status: 303 See Other\r\n";
        print "Location: bbs.cgi\r\n\r\n";
        exit;
    }

    my $name       = $form{name} // '';
    my $body       = $form{body} // '';
    my $delete_key = $form{delete_key} // '';
    s/^\s+|\s+$//g for $name, $body;                # 前後の空白を取る
    $name = '名無しさん' if $name eq '';             # 当時の掲示板の定番

    my @errors;
    push @errors, '本文を入れてください'           if $body eq '';
    push @errors, '本文は500文字以内にしてください' if length $body > 500;   # use utf8 と decode の後なので、バイトではなく文字で数える
    push @errors, '名前は30文字以内にしてください'  if length $name > 30;
    error_page('400 Bad Request', '投稿できませんでした', @errors) if @errors;

    # IDは最後の投稿のIDに1を足す。「最後のIDを読む」から「追記する」までを、1つのプロセスずつにする
    # （ロックしないと、2つのプロセスが同じ最後のIDを読み、同じIDで追記する。ステップ4で100件中1件起きた）
    my $lock = lock(LOCK_EX);
    my @all = read_posts();                          # 新しい順
    my $id = @all ? $all[0]{id} + 1 : 1;
    open(my $fh, '>>:encoding(UTF-8)', $DATA_FILE) or die "書き込めません: $!";
    print $fh join("\t", $id, time, escape_field($name), escape_field($body), escape_field(hash_key($delete_key))), "\n";
    close $fh;
    close $lock;                                     # ここでロックを外す

    # Post/Redirect/Get: HTMLを返さずに、一覧へリダイレクトする（リロードで二重に投稿されないように）
    print "Status: 303 See Other\r\n";
    print "Location: bbs.cgi#post-$id\r\n\r\n";
    exit;
}

my $read_lock = lock(LOCK_SH);
my @posts = read_posts();
close $read_lock;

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

print <<'HTML';
<form method="post" action="bbs.cgi">
  <input type="hidden" name="action" value="delete">
  <p>記事No. <input name="id" size="5"> 削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">削除する</button></p>
</form>
</body>
</html>
HTML
