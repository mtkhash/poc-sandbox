<?php
// 問3の実験用: 管理者でなければログイン画面へリダイレクトする…が、exit を書き忘れた管理画面
$is_admin = ($_COOKIE['role'] ?? '') === 'admin';
if (!$is_admin) {
    header('Location: /login.php', true, 302);
    // exit; ← 書き忘れ
}
?>
<h1>管理画面</h1>
<p>会員のメールアドレス一覧: alice@example.com, bob@example.com</p>
<?php
file_put_contents('/tmp/admin.log', "管理画面の処理が動いた（is_admin=" . var_export($is_admin, true) . "）\n", FILE_APPEND);
