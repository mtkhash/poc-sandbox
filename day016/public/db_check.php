<?php
// ステップ2: PHPからMySQLにつながるか、どのユーザー・文字コードでつないでいるか
header('Content-Type: text/plain; charset=UTF-8');

$dsn = sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME'));
$pdo = new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'));

$row = $pdo->query('SELECT VERSION() AS version, CURRENT_USER() AS user, CONNECTION_ID() AS conn,
    @@character_set_client AS client, @@character_set_connection AS connection,
    @@character_set_results AS results, @@collation_connection AS collation')->fetch(PDO::FETCH_ASSOC);
echo "PHPのPID: ", getmypid(), "\n";
foreach ($row as $k => $v) {
    echo str_pad($k, 12), $v, "\n";
}
