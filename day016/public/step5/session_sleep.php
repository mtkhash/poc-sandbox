<?php
// ステップ5: セッションを開いたまま2秒かかるページ。同じCookieで同時に2回開くと、どうなるか
session_start();                          // ここでセッションのファイルをロックする（終わるまでほかのリクエストは待つ）
if (isset($_GET['close'])) {
    session_write_close();                // 書き終えたら、すぐにロックを外す
}
sleep(2);
echo date('H:i:s'), " PID ", getmypid(), "\n";
