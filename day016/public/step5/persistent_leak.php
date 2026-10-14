<?php
// ステップ5の問2: 持続的な接続で、前のリクエストが途中で終わったら、次のリクエストに何が残るか
header('Content-Type: text/plain; charset=UTF-8');
$dsn = sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME'));
$pdo = new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'), [PDO::ATTR_PERSISTENT => true]);
$pid = getmypid();
$conn = $pdo->query('SELECT CONNECTION_ID()')->fetchColumn();

switch ($_GET['mode'] ?? 'check') {
    case 'pdo':      // PDO の beginTransaction で始め、INSERT した後、COMMIT せずにエラーで止まる
        $pdo->beginTransaction();
        $pdo->exec("INSERT INTO posts (name, body, delete_key_hash) VALUES ('途中', 'pdoの途中', '')");
        $pdo->exec("SET @secret = '前の人の値'");
        echo "PID $pid 接続 $conn: beginTransaction → INSERT → エラーで終わる\n";
        throw new RuntimeException('途中で失敗');
    case 'sql':      // SQL の START TRANSACTION で始め（PDOは知らない）、同じように止まる
        $pdo->exec('START TRANSACTION');
        $pdo->exec("INSERT INTO posts (name, body, delete_key_hash) VALUES ('途中', 'sqlの途中', '')");
        echo "PID $pid 接続 $conn: START TRANSACTION → INSERT → エラーで終わる\n";
        throw new RuntimeException('途中で失敗');
    default:         // 次の人: 同じ接続に何が残っているか
        // 確定していない行は、入れた接続からだけ見える。見えれば、前の人のトランザクションが続いている
        $r = $pdo->query("SELECT @secret AS secret, (SELECT COUNT(*) FROM posts WHERE name = '途中') AS visible")->fetch(PDO::FETCH_ASSOC);
        echo "PID $pid 接続 $conn: @secret=", var_export($r['secret'], true), " / この接続から途中の行が見える=$r[visible]\n";
        if (isset($_GET['insert'])) {   // 次の人が自分の投稿をして COMMIT すると、前の人の途中の行はどうなるか
            $pdo->beginTransaction();
            $pdo->exec("INSERT INTO posts (name, body, delete_key_hash) VALUES ('次の人', 'x', '')");
            $pdo->commit();
            echo "  → 次の人が自分の行を COMMIT した\n";
        }
}
