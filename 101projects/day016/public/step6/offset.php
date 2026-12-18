<?php
// ステップ6: OFFSET で深いページを読む（アプリのユーザーで動かし、スロークエリログに残るかを見る）
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
$offset = (int) ($_GET['offset'] ?? 0);
$t = microtime(true);
$rows = db()->query("SELECT id, name, body, created_at FROM posts ORDER BY id DESC LIMIT 20 OFFSET $offset")->fetchAll();
printf("OFFSET %d: %d件 / %.1f ms\n", $offset, count($rows), (microtime(true) - $t) * 1000);
