<?php
// ステップ5: 1回のリクエストで、何が残っていて、何が毎回作り直されるか
require __DIR__ . '/../db.php';
session_start();                                       // セッション（Cookie の PHPSESSID と、サーバーのファイル）を始める
header('Content-Type: text/plain; charset=UTF-8');

$pid = getmypid();

// 置き場所ごとのカウンター
$GLOBALS['count'] = ($GLOBALS['count'] ?? 0) + 1;      // グローバル変数: このリクエストの中だけ
$child = apcu_inc("child:$pid");                       // APCu: この子プロセスが受けた回数（キーをPIDごとに分ける）
$all   = apcu_inc('all');                              // APCu: サーバー全体で受けた回数
$_SESSION['count'] = ($_SESSION['count'] ?? 0) + 1;    // セッション: このブラウザ（Cookie）ごと

// DBの接続: 普通の接続と、持続的な接続（PDO::ATTR_PERSISTENT）で、MySQLの接続の番号を比べる
$dsn = sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME'));
$normal     = new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'));
$persistent = new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'), [PDO::ATTR_PERSISTENT => true]);

printf("PID %d（親 %d）| グローバル %d | APCu この子 %d・全体 %d | セッション %d | 接続 普通 %d・持続 %d\n",
    $pid, posix_getppid(), $GLOBALS['count'], $child, $all, $_SESSION['count'],
    $normal->query('SELECT CONNECTION_ID()')->fetchColumn(),
    $persistent->query('SELECT CONNECTION_ID()')->fetchColumn());
