<?php
// ステップ5: リクエストの終わりに、何がどの順で動くか。?exit=1 なら途中で exit する
header('Content-Type: text/plain; charset=UTF-8');

function log_line(string $s): void
{
    // 画面への出力は途中で終わっている場合があるので、ファイルにも書く
    file_put_contents('/tmp/shutdown.log', $s . "\n", FILE_APPEND);
    echo $s, "\n";
}

class Holder
{
    public function __construct(public string $name) {}
    public function __destruct() { log_line("4. デストラクタ（{$this->name} が捨てられる）"); }
}

register_shutdown_function(fn() => log_line('3. register_shutdown_function（スクリプトの終わりに呼ぶ関数）'));
session_start();
$_SESSION['at'] = date('H:i:s');
$h = new Holder('グローバル変数 $h');
log_line('1. スクリプトの本体');
if (isset($_GET['exit'])) {
    exit;   // 途中で終わっても、3と4は動く
}
log_line('2. スクリプトの最後の行');
