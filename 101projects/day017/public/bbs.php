<?php
// LEMPの掲示板（day16のLAMPの掲示板をそのまま持ってきた）。上半分でリクエストを処理してデータを用意し、下半分のHTMLに埋め込む
require __DIR__ . '/db.php';

const MAX_BODY_BYTES = 10_000;

// セッションを始める（Cookie の PHPSESSID と、サーバー側のファイル。ステップ5・8）。
// CSRFトークンを、このブラウザのセッションに1つ持つ。フォームに埋め、POSTの時に突き合わせる
session_start();
if (empty($_SESSION['csrf'])) {
    $_SESSION['csrf'] = bin2hex(random_bytes(32));
}

// エラーの画面を返して終わる。状態コードは http_response_code で決める（day15では Status: ヘッダーを自分で書いた）
function error_page(int $status, string $title, array $messages): never
{
    http_response_code($status);
    ?>
<!DOCTYPE html>
<html lang="ja"><head><meta charset="UTF-8"><title>エラー</title></head><body>
<h1><?= h($title) ?></h1>
<ul>
<?php foreach ($messages as $m): ?>
<li><?= h($m) ?></li>
<?php endforeach; ?>
</ul>
<p><a href="bbs.php">戻る</a></p>
</body></html>
<?php
    exit;
}

// フォームの値を文字列として受け取る。name[]=x のように送られると配列になるので、文字列でなければ空にする
function form_string(string $key): string
{
    $v = $_POST[$key] ?? '';
    return is_string($v) ? $v : '';
}

// 前後の空白を取る。/u を付けると \s が全角の空白（U+3000）にも当たる。PHPの trim() は全角の空白を取らない
function strip(string $s): string
{
    return preg_replace('/\A\s+|\s+\z/u', '', $s) ?? $s;
}

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    // 大きさを確かめる。PHPは本文をもう読み終えている（ステップ1の問2）が、post_max_size（8M）より
    // ずっと小さい掲示板の上限で断る。post_max_size を超えた時は $_POST が空になるので、ここで413にできる
    if ((int) ($_SERVER['CONTENT_LENGTH'] ?? 0) > MAX_BODY_BYTES) {
        error_page(413, '投稿できませんでした', ['本文が大きすぎます']);
    }

    // CSRF: フォームに埋めたトークンと、セッションのトークンが一致しなければ断る。
    // 別のサイトのページからは、このセッションのトークンを読めないので、正しい値を送れない。
    // hash_equals は、一致した文字数で時間が変わらない比べ方（day5の署名の実験と同じ）
    if (!hash_equals($_SESSION['csrf'], form_string('csrf'))) {
        error_page(403, '受け付けられません', ['フォームの有効期限が切れたか、別のサイトからの送信です。戻って入れ直してください']);
    }

    if (form_string('action') === 'delete') {
        $id = filter_input(INPUT_POST, 'id', FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if (!$id) {
            error_page(400, '削除できませんでした', ['記事No.を数字で入れてください']);
        }
        $pdo = db();
        $st = $pdo->prepare('SELECT delete_key_hash FROM posts WHERE id = ?');
        $st->execute([$id]);
        $hash = $st->fetchColumn();
        // 「投稿がない」と「削除キーが違う」は言い分けない（存在を探られないように）。
        // 削除キーが空の投稿（hash が ''）は、password_verify が必ず false になり、消せない
        if ($hash === false || !password_verify(form_string('delete_key'), $hash)) {
            error_page(403, '削除できませんでした', ['記事No.か削除キーが違います']);
        }
        $pdo->prepare('DELETE FROM posts WHERE id = ?')->execute([$id]);
        header('Location: bbs.php', true, 303);
        exit;
    }

    $name       = strip(form_string('name'));
    $body       = strip(form_string('body'));
    $delete_key = form_string('delete_key');
    if ($name === '') {
        $name = '名無しさん';                       // 当時の掲示板の定番（day15と同じ）
    }
    $body = str_replace(["\r\n", "\r"], "\n", $body); // textarea の改行（CRLF）を LF にそろえる

    $errors = [];
    if (!mb_check_encoding($name . $body . $delete_key, 'UTF-8')) {
        $errors[] = '文字コードが正しくありません'; // PHPは届いたバイトをそのまま $_POST に入れる。UTF-8として正しいかは確かめない
    }
    if ($body === '') {
        $errors[] = '本文を入れてください';
    }
    if (mb_strlen($body) > 500) {                   // mb_strlen は文字で数える。strlen はバイトで数える
        $errors[] = '本文は500文字以内にしてください';
    }
    if (mb_strlen($name) > 30) {
        $errors[] = '名前は30文字以内にしてください';
    }
    if ($errors) {
        error_page(400, '投稿できませんでした', $errors);
    }

    // 削除キーはハッシュにして保存する。空なら消せない投稿（day15と同じ）。詳しくはステップ8
    $hash = $delete_key === '' ? '' : password_hash($delete_key, PASSWORD_DEFAULT);

    $pdo = db();
    $st = $pdo->prepare('INSERT INTO posts (name, body, delete_key_hash) VALUES (?, ?, ?)');
    $st->execute([$name, $body, $hash]);
    $id = $pdo->lastInsertId();                     // MySQLが AUTO_INCREMENT で振ったID（この接続で最後に入れた行）

    // Post/Redirect/Get: HTMLを返さずに、一覧へリダイレクトする（リロードで二重に投稿されないように）
    header("Location: bbs.php#post-$id", true, 303);
    exit;
}

// 20件ずつ表示する。?before=ID なら、そのIDより古い投稿から（キーセットページング。ステップ6）。
// OFFSET で「何件目から」と数えると、深いページほど読み飛ばす分が増えて遅くなる
const PER_PAGE = 20;
$before = filter_input(INPUT_GET, 'before', FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
$st = db()->prepare(
    'SELECT id, name, body, created_at FROM posts'
    . ($before ? ' WHERE id < :before' : '')
    . ' ORDER BY id DESC LIMIT ' . (PER_PAGE + 1)     // 1件多く読み、次のページがあるかを知る
);
$st->execute($before ? ['before' => $before] : []);
$posts = $st->fetchAll();
$has_next = count($posts) > PER_PAGE;
$posts = array_slice($posts, 0, PER_PAGE);

// created_at はUTCで入っている（ステップ2）。表示する時に日本時間にする
function jst(string $utc): string
{
    return (new DateTimeImmutable($utc, new DateTimeZone('UTC')))
        ->setTimezone(new DateTimeZone('Asia/Tokyo'))
        ->format('Y-m-d H:i:s');
}
?>
<!DOCTYPE html>
<html lang="ja">
<head><meta charset="UTF-8"><title>LEMP掲示板</title></head>
<body>
<h1>LEMP掲示板</h1>
<form method="post" action="bbs.php">
  <input type="hidden" name="csrf" value="<?= h($_SESSION['csrf']) ?>">
  <p>名前 <input name="name" maxlength="30"></p>
  <p><textarea name="body" rows="4" cols="60" maxlength="500"></textarea></p>
  <p>削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">投稿する</button></p>
</form>
<hr>
<p>新しい順に<?= PER_PAGE ?>件ずつ表示<?= $before ? h("（No.{$before} より前）") : '' ?>　<a href="bbs.php">最新へ</a></p>
<?php foreach ($posts as $p): ?>
<div id="post-<?= h((string) $p['id']) ?>">
<p><b><?= h($p['name']) ?></b>　<?= h(jst($p['created_at'])) ?>　No.<?= h((string) $p['id']) ?></p>
<p><?= nl2br(h($p['body'])) ?></p>
</div>
<hr>
<?php endforeach; ?>
<?php if ($has_next): ?>
<p><a href="bbs.php?before=<?= h((string) end($posts)['id']) ?>">古い投稿へ</a></p>
<?php endif; ?>
<form method="post" action="bbs.php">
  <input type="hidden" name="csrf" value="<?= h($_SESSION['csrf']) ?>">
  <input type="hidden" name="action" value="delete">
  <p>記事No. <input name="id" size="5"> 削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">削除する</button></p>
</form>
</body>
</html>
