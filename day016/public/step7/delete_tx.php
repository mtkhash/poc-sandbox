<?php
// ステップ7: 削除を「削除の記録を書く → 投稿を消す」の2つの操作にし、間で失敗させる
// ?engine=i（InnoDB）か m（MyISAM）、?id=消す投稿、?fail=1 で間で失敗させる
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
$e    = ($_GET['engine'] ?? 'i') === 'm' ? 'm' : 'i';
$id   = (int) ($_GET['id'] ?? 0);
$fail = isset($_GET['fail']);
$pdo  = db();

try {
    $pdo->beginTransaction();                                         // ここから先を、まとめて成功か、まとめてなかったことに
    $pdo->prepare("INSERT INTO deletion_log_$e (post_id) VALUES (?)")->execute([$id]);
    if ($fail) {
        throw new RuntimeException('削除の記録を書いた後、投稿を消す前に失敗した');
    }
    $pdo->prepare("DELETE FROM posts_$e WHERE id = ?")->execute([$id]);
    $pdo->commit();
    echo "成功: 記録を書いて、投稿 $id を消した\n";
} catch (Throwable $ex) {
    echo "失敗: ", $ex->getMessage(), "\n";
    if ($pdo->inTransaction()) {
        $pdo->rollBack();                                             // 途中までの変更を取り消す
        echo "ROLLBACK した\n";
    }
}
$log   = $pdo->query("SELECT GROUP_CONCAT(post_id) FROM deletion_log_$e")->fetchColumn();
$posts = $pdo->query("SELECT GROUP_CONCAT(id) FROM posts_$e")->fetchColumn();
echo "削除の記録: ", $log ?? '(なし)', " / 残っている投稿: $posts\n";
