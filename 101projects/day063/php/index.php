<?php
// day63 ステップ3: ?persistent=1 ならワーカーごとに接続を開いたまま持つ。既定はリクエストごとに繋いで閉じる
$db = new PDO('pgsql:host=pg;dbname=lab', 'app', 'app', [PDO::ATTR_PERSISTENT => isset($_GET['persistent'])]);
$db->query('select pg_sleep(0.05)');
echo "ok\n";
