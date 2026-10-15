<?php
// ステップ9: 当時よくあった、危ないアップロード。拡張子だけで判定し、元のファイル名のまま保存する
// ?show=1 で、今あるファイルの一覧を出す
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
$dir = '/var/www/html/uploads';

if (isset($_GET['show'])) {
    echo "uploads/ の中身:\n";
    foreach (array_diff(scandir($dir), ['.', '..']) as $f) echo "  $f\n";
    exit;
}

if ($_SERVER['REQUEST_METHOD'] === 'POST' && isset($_FILES['image'])) {
    $f = $_FILES['image'];
    if ($f['error'] !== UPLOAD_ERR_OK) {
        echo "アップロードのエラー: {$f['error']}\n"; exit;  // 2 = upload_max_filesize 超過 など
    }
    // 送られてきた Content-Type（$_FILES['type']）だけで判定する ← ここが危ない。この値はブラウザ（攻撃者）が決める
    if (!in_array($f['type'], ['image/jpeg', 'image/png', 'image/gif'], true)) {
        echo "画像だけ: {$f['type']} は不可\n"; exit;
    }
    $dest = "$dir/{$f['name']}";
    move_uploaded_file($f['tmp_name'], $dest);
    echo "保存した: /uploads/{$f['name']}\n";
    echo "送られてきた Content-Type（信用できない）: {$f['type']}\n";
    exit;
}
echo "POST で image を送る\n";
