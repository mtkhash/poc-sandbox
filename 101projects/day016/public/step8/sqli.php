<?php
// ステップ8-1: SQLインジェクション。当時の掲示板の作り（削除キーは平文、SQLは文字列のつなぎ合わせ）を再現する
// ?mode=concat（つなぎ合わせ）| escape（mysqli_real_escape_string）| prepare（プリペアドステートメント）
// ?action=delete&id=..&key=..（削除）| ?action=search&name=..（名前で探す）
header('Content-Type: text/plain; charset=UTF-8');
mysqli_report(MYSQLI_REPORT_ERROR | MYSQLI_REPORT_STRICT);           // エラーで例外を投げる（PHP 8.1 からの既定）
$db = new mysqli(getenv('DB_HOST'), getenv('DB_USER'), getenv('DB_PASSWORD'), getenv('DB_NAME'));
$db->set_charset('utf8mb4');

$mode   = $_GET['mode'] ?? 'concat';
$action = $_GET['action'] ?? 'search';
$id     = $_GET['id'] ?? '';
$key    = $_GET['key'] ?? '';
$name   = $_GET['name'] ?? '';

if ($mode === 'escape') {                                            // 当時の対策: 文字列の中の ' などの前に \ を付ける
    $id   = $db->real_escape_string($id);
    $key  = $db->real_escape_string($key);
    $name = $db->real_escape_string($name);
}

if ($action === 'delete') {
    if ($mode === 'prepare') {                                       // 値はSQLと別に送る
        $st = $db->prepare('DELETE FROM posts_old WHERE id = ? AND delete_key = ?');
        $st->bind_param('is', $id, $key);
        $st->execute();
        $n = $st->affected_rows;
        $sql = 'DELETE FROM posts_old WHERE id = ? AND delete_key = ?（値は別に送る）';
    } else {
        $sql = "DELETE FROM posts_old WHERE id = $id AND delete_key = '$key'";
        $db->query($sql);
        $n = $db->affected_rows;
    }
    echo "SQL: $sql\n消した行の数: $n\n";
} else {
    if ($mode === 'prepare') {
        $st = $db->prepare('SELECT id, name, body FROM posts_old WHERE name = ?');
        $st->bind_param('s', $name);
        $st->execute();
        $rows = $st->get_result()->fetch_all(MYSQLI_ASSOC);
        $sql = 'SELECT id, name, body FROM posts_old WHERE name = ?（値は別に送る）';
    } else {
        $sql = "SELECT id, name, body FROM posts_old WHERE name = '$name'";
        $rows = $db->query($sql)->fetch_all(MYSQLI_ASSOC);
    }
    echo "SQL: $sql\n";
    foreach ($rows as $r) {
        echo implode(' | ', $r), "\n";
    }
}
