<?php
// ステップ8-2: h() を付けていても防げないXSS。名前に「ホームページURL」を付け、<a href> に入れる
// ?url=... で受け取る。?guard=1 なら http/https だけを許す
require __DIR__ . '/../db.php';
$url = $_GET['url'] ?? '';
$ok  = !isset($_GET['guard']) || preg_match('#\Ahttps?://#i', $url);  // http:// か https:// で始まるか
?>
<!DOCTYPE html><html lang="ja"><meta charset="UTF-8"><body>
<?php if ($ok && $url !== ''): ?>
<a href="<?= h($url) ?>">リンク</a>   <!-- h() は通している -->
<?php else: ?>
<span>URLは http:// か https:// で始めてください: <?= h($url) ?></span>
<?php endif ?>
</body></html>
