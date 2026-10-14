<?php
// ステップ4の実験用: bbs.php の守りを外すと何が起きるか（?case= で選ぶ）
require __DIR__ . '/../db.php';
header('Content-Type: text/plain; charset=UTF-8');
switch ($_GET['case'] ?? '') {
    case 'array':   // is_string を確かめずに trim する
        echo "trim の結果: [", trim($_POST['body'] ?? ''), "]\n";
        break;
    case 'utf8':    // UTF-8 として正しいかを確かめずに INSERT する（posts ではなく、入れた後に取り消す）
        $pdo = db();
        $pdo->beginTransaction();
        $pdo->prepare('INSERT INTO posts (name, body, delete_key_hash) VALUES (?, ?, ?)')->execute(['x', $_POST['body'], '']);
        $pdo->rollBack();
        echo "入った\n";
        break;
    case 'noexit':  // header('Location') の後に exit を書かない
        header('Location: /bbs.php', true, 303);
        echo "リダイレクトの後も、ここが動いている\n";
        file_put_contents('/tmp/noexit.log', date('c') . " exit を書き忘れた後の処理が動いた\n", FILE_APPEND);
        break;
}
