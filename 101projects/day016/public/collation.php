<?php
// ステップ2: 照合順序は、どこで決まるか（接続の照合順序と、列の照合順序）
header('Content-Type: text/plain; charset=UTF-8');
$pdo = new PDO(sprintf('mysql:host=%s;dbname=%s;charset=utf8mb4', getenv('DB_HOST'), getenv('DB_NAME')), getenv('DB_USER'), getenv('DB_PASSWORD'));
echo "接続の照合順序: ", $pdo->query('SELECT @@collation_connection')->fetchColumn(), "\n";
echo "文字列どうし 'ハハ' = 'パパ': ", $pdo->query("SELECT 'ハハ' = 'パパ'")->fetchColumn(), "\n";
$st = $pdo->prepare('SELECT COUNT(*) FROM posts WHERE name = ?');
$st->execute(['パパ']);
echo "列と比べる name = 'パパ'（列は utf8mb4_0900_ai_ci）: ", $st->fetchColumn(), " 件見つかった\n";
