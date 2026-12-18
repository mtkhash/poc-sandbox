<?php
// ステップ9: 安全なアップロード。守りを3枚重ねる
header('Content-Type: text/plain; charset=UTF-8');
$dir = '/var/www/html/uploads';

if ($_SERVER['REQUEST_METHOD'] !== 'POST' || !isset($_FILES['image'])) {
    echo "POST で image を送る\n";
    exit;
}
$f = $_FILES['image'];
if ($f['error'] !== UPLOAD_ERR_OK) {
    echo "アップロードのエラー: {$f['error']}\n";
    exit;
}

// 1枚目: 中身で判定する。先頭のバイト（マジックナンバー）を finfo で見て、画像の種類と拡張子を決める。
//        送られてきたファイル名・Content-Type は使わない（どちらも攻撃者が決められる）
$mime = (new finfo(FILEINFO_MIME_TYPE))->file($f['tmp_name']);
$ext  = ['image/jpeg' => 'jpg', 'image/png' => 'png', 'image/gif' => 'gif'][$mime] ?? null;
if ($ext === null) {
    echo "画像ではありません（中身は {$mime}）\n";
    exit;
}

// 2枚目: ファイル名をサーバーで付け直す。元の名前（cat.php や ../ を含みうる）は捨てる
$name = bin2hex(random_bytes(8)) . '.' . $ext;
move_uploaded_file($f['tmp_name'], "{$dir}/{$name}");
echo "保存した: /uploads/{$name}（中身は {$mime}）\n";
