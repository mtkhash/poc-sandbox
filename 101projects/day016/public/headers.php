<?php
// 本文を1文字でも出した後に header() を呼ぶとどうなるか
echo "先に本文を出す\n";
header('X-Day16: late');
echo "header() の後\n";
