<?php
// ステップ5: 正常に終わったリクエストでも、持続的な接続に状態が残るか
header('Content-Type: text/plain; charset=UTF-8');
$dsn = sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME'));
$pdo = new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'), [PDO::ATTR_PERSISTENT => true]);
$pid  = getmypid();
$conn = $pdo->query('SELECT CONNECTION_ID()')->fetchColumn();

if (isset($_GET['set'])) {
    // 前の人: 接続に状態を付けて、エラーなく普通に終わる
    $pdo->exec("SET @user = 'alice'");                          // 接続の変数
    $pdo->exec("SET SESSION time_zone = '+09:00'");             // 接続ごとの設定
    $pdo->query("SELECT GET_LOCK('nightly-job', 0)")->fetchColumn();                  // 名前付きのロック（RELEASE_LOCK を忘れた）
    echo "PID $pid 接続 $conn: 状態を付けて、正常に終わった\n";
    exit;
}
// 次の人: 何も付けていないはずの接続
$r = $pdo->query("SELECT @user AS user, @@session.time_zone AS tz, IS_USED_LOCK('nightly-job') AS lock_owner")->fetch(PDO::FETCH_ASSOC);
printf("PID %d 接続 %d: @user=%s / time_zone=%s / nightly-job のロックを持っている接続=%s\n",
    $pid, $conn, var_export($r['user'], true), $r['tz'], var_export($r['lock_owner'], true));
