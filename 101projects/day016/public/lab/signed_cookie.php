<?php
// 署名した値を作る・確かめる（JWT と同じ考え方を、最小限で）。コマンドラインで動かす
const SECRET = 'サーバーだけが知っている秘密の鍵';   // 本当は環境変数などから読む

function b64(string $s): string { return rtrim(strtr(base64_encode($s), '+/', '-_'), '='); }

// 発行: 中身（JSON）と、中身と秘密の鍵から作った署名を「.」でつなぐ
function issue(array $claims): string
{
    $payload = b64(json_encode($claims, JSON_UNESCAPED_UNICODE));
    return $payload . '.' . b64(hash_hmac('sha256', $payload, SECRET, true));
}

// 確かめる: 署名を作り直して一致するか → 期限 → ここで初めて中身を信じる
function verify(string $token): ?array
{
    [$payload, $sig] = explode('.', $token) + [1 => ''];
    if (!hash_equals(b64(hash_hmac('sha256', $payload, SECRET, true)), $sig)) {
        return null;                                  // 書き換えられている（または別の鍵で作られた）
    }
    $claims = json_decode(base64_decode(strtr($payload, '-_', '+/')), true);
    if (($claims['exp'] ?? 0) < time()) {
        return null;                                  // 期限切れ
    }
    return $claims;
}

$token = issue(['user' => 'alice', 'role' => 'member', 'exp' => time() + 3600]);
echo "1. 発行したトークン: $token\n";
echo "2. 秘密の鍵がなくても中身は読める: ", base64_decode(strtr(explode('.', $token)[0], '-_', '+/')), "\n";
echo "3. そのまま確かめる: ", json_encode(verify($token), JSON_UNESCAPED_UNICODE), "\n";

// 利用者が中身を role=admin に書き換えて送ってきた
$forged = b64(json_encode(['user' => 'alice', 'role' => 'admin', 'exp' => time() + 3600])) . '.' . explode('.', $token)[1];
echo "4. role を admin に書き換えたもの: ", json_encode(verify($forged)), "\n";

$expired = issue(['user' => 'alice', 'role' => 'member', 'exp' => time() - 1]);
echo "5. 期限切れ: ", json_encode(verify($expired)), "\n";
