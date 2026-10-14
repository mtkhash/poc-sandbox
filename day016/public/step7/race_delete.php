<?php
// ステップ7の問1: 「SELECT で確かめる → 1秒かかる処理 → 削除の記録を書く → DELETE」を、2人が同時に動かす
// ?id=消す投稿、?who=名前、?lock=1 なら SELECT に FOR UPDATE を付ける
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
$id = (int) $_GET['id']; $who = $_GET['who'] ?? '?'; $lock = isset($_GET['lock']);
$pdo = db();
$pdo->beginTransaction();
$t = fn() => date('H:i:s') . substr((string) microtime(true), 10, 4);
echo "$who {$t()} SELECT", $lock ? ' FOR UPDATE' : '', " を送る\n";
$row = $pdo->query("SELECT id, delete_key_hash FROM posts_r WHERE id = $id" . ($lock ? ' FOR UPDATE' : ''))->fetch();
echo "$who {$t()} 読めた: ", $row ? "投稿 $id はある" : "投稿 $id はない", "\n";
if (!$row) { $pdo->rollBack(); echo "$who → 「その投稿はありません」\n"; exit; }
sleep(1);                                                    // 削除キーを確かめる処理のつもり（password_verify は実際に重い）
$pdo->prepare('INSERT INTO deletion_log_r (post_id, who) VALUES (?, ?)')->execute([$id, $who]);
$n = $pdo->exec("DELETE FROM posts_r WHERE id = $id");
$pdo->commit();
echo "$who {$t()} 消した行の数: $n → 「削除しました」\n";
