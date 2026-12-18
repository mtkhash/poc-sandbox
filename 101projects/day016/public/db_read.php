<?php
// ステップ2: PHP（utf8mb4でつなぐ）から、入っている投稿をそのまま読む
header('Content-Type: text/plain; charset=UTF-8');
$pdo = new PDO(sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME')), getenv('DB_USER'), getenv('DB_PASSWORD'));
foreach ($pdo->query('SELECT id, name, body FROM posts ORDER BY id') as $r) {
    echo $r['id'], "\t", $r['name'], "\t", $r['body'], "\n";
}
