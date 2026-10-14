<?php
// ステップ6: 全件を fetchAll した時に、PHPのメモリをどれだけ使うか
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
$t = microtime(true);
$posts = db()->query('SELECT id, name, body, created_at FROM posts ORDER BY id DESC')->fetchAll();
printf("%d件 / %.0f ms / 使ったメモリの最大 %.1f MB（memory_limit %s）\n",
    count($posts), (microtime(true) - $t) * 1000, memory_get_peak_usage() / 1024 / 1024, ini_get('memory_limit'));
