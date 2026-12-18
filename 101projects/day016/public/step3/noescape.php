<?php
// LAMPの掲示板。上半分でデータを用意し、下半分のHTMLに埋め込む
require __DIR__ . '/../db.php';

$posts = db()->query('SELECT id, name, body, created_at FROM posts ORDER BY id DESC')->fetchAll();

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
<head><meta charset="UTF-8"><title>LAMP掲示板</title></head>
<body>
<h1>LAMP掲示板</h1>
<form method="post" action="bbs.php">
  <p>名前 <input name="name" maxlength="30"></p>
  <p><textarea name="body" rows="4" cols="60" maxlength="500"></textarea></p>
  <p>削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">投稿する</button></p>
</form>
<hr>
<p><?= count($posts) ?>件</p>
<?php foreach ($posts as $p): ?>
<div id="post-<?= h((string) $p['id']) ?>">
<p><b><?= $p['name'] ?></b>　<?= h(jst($p['created_at'])) ?>　No.<?= h((string) $p['id']) ?></p>
<p><?= nl2br(h($p['body'])) ?></p>
</div>
<hr>
<?php endforeach; ?>
<form method="post" action="bbs.php">
  <input type="hidden" name="action" value="delete">
  <p>記事No. <input name="id" size="5"> 削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">削除する</button></p>
</form>
</body>
</html>
