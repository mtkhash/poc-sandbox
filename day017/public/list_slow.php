<?php
require __DIR__ . '/db.php';
usleep(100000); // 重い処理の代わり（100ms）
$posts = db()->query('SELECT id,name,body,created_at FROM posts ORDER BY id DESC LIMIT 20')->fetchAll();
header('Content-Type: text/html; charset=UTF-8');
echo "<!doctype html><title>一覧</title><p>生成時刻 ", date('H:i:s'), " pid=", getmypid(), "</p>";
foreach ($posts as $p) { echo "<div><b>", h($p['name']), "</b> ", h($p['body']), "</div>"; }
