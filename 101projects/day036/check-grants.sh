#!/bin/bash
# モジュールのロール（products/sns/db/migrations/009）の権限を、1文ずつ確かめる（day36 ステップ3）。
# superuser の接続で SET ROLE して流し、必ず ROLLBACK する（データは変わらない）。権限の検査は行があるかに関わらず実行の前に済むので、表が空でもよい
# 使い方: day036/check-grants.sh   （products/sns で db が起動していること）
cd "$(dirname "$0")/../products/sns" || exit 1
fail=0
run() { # 役割 期待(allow|deny) 説明 SQL
  local out
  out=$(docker compose exec -T db psql -U app -d sns -X -q -At -v ON_ERROR_STOP=1 -c "BEGIN; SET LOCAL ROLE $1; $4; ROLLBACK" 2>&1)
  if [ "$2" = deny ]; then
    if grep -q 'permission denied' <<<"$out"; then echo "OK   $1 断られる: $3"; else echo "NG   $1 通ってしまった: $3 → $out"; fail=1; fi
  else
    if grep -q 'ERROR' <<<"$out"; then echo "NG   $1 断られた: $3 → $out"; fail=1; else echo "OK   $1 通る: $3"; fi
  fi
}
U='00000000-0000-0000-0000-000000000000'
# --- social ---
S=sns_social
run $S allow "プロフィールの列を読む（Profile・Parts・投稿に添える名前・見える範囲）" "SELECT id, name, display_name, bio, is_private, created_at FROM users WHERE name = 'x'"
run $S allow "プロフィールを書く（Update）" "UPDATE users SET display_name = 'a', bio = 'b', is_private = false WHERE id = '$U'"
run $S allow "投稿と users の JOIN" "SELECT p.id, u.name FROM posts p JOIN users u ON u.id = p.author_id"
run $S allow "自分の表（follows・posts・likes・moderations）を書く" "DELETE FROM follows WHERE follower_id = '$U'; DELETE FROM posts WHERE author_id = '$U'; DELETE FROM likes WHERE user_id = '$U'; DELETE FROM moderations WHERE verdict = 'x'"
run $S deny  "password_hash を読む" "SELECT password_hash FROM users"
run $S deny  "email を読む" "SELECT email FROM users"
run $S deny  "token_generation を読む" "SELECT token_generation FROM users"
run $S deny  "SELECT * （認証の列が混じる）" "SELECT * FROM users"
run $S deny  "password_hash を書く" "UPDATE users SET password_hash = 'x' WHERE id = '$U'"
run $S deny  "token_generation を進める" "UPDATE users SET token_generation = token_generation + 1 WHERE id = '$U'"
run $S deny  "利用者を作る" "INSERT INTO users (name, display_name, password_hash) VALUES ('zz', 'zz', 'x')"
run $S deny  "利用者を消す" "DELETE FROM users WHERE id = '$U'"
run $S deny  "account の表を読む（api_keys）" "SELECT key_hash FROM api_keys"
run $S deny  "account の表を書く（refresh_tokens）" "DELETE FROM refresh_tokens"
run $S deny  "account の表を読む（identities・password_resets・email_verifications）" "SELECT 1 FROM identities; SELECT 1 FROM password_resets"
# --- account ---
A=sns_account
run $A allow "認証の列を読む（ログイン・リセット・確認・ミドルウェア）" "SELECT id, name, password_hash, email, token_generation FROM users WHERE name = 'x'"
run $A allow "登録（INSERT と応答の列）" "INSERT INTO users (name, display_name, password_hash) VALUES ('zz', 'zz', 'x') RETURNING id, name, display_name, bio, is_private, created_at"
run $A allow "リセット（password_hash・token_generation・email を書く）" "UPDATE users SET password_hash = 'y', email = 'a@example.test', token_generation = token_generation + 1 WHERE id = '$U'"
run $A allow "行のロック（SELECT … FOR UPDATE）" "SELECT 1 FROM users WHERE id = '$U' FOR UPDATE"
run $A allow "API キーから持ち主を引く（JOIN）" "SELECT k.id, u.id, u.name FROM api_keys k JOIN users u ON u.id = k.user_id"
run $A allow "自分の表を書く" "DELETE FROM refresh_tokens; DELETE FROM identities; DELETE FROM api_keys; DELETE FROM password_resets; DELETE FROM email_verifications"
run $A deny  "プロフィールを書く（bio）" "UPDATE users SET bio = 'x' WHERE id = '$U'"
run $A deny  "プロフィールを書く（is_private）" "UPDATE users SET is_private = true WHERE id = '$U'"
run $A deny  "登録で bio を指定する" "INSERT INTO users (name, display_name, password_hash, bio) VALUES ('zz', 'zz', 'x', 'b')"
run $A deny  "利用者を消す" "DELETE FROM users WHERE id = '$U'"
run $A deny  "social の表を読む（posts）" "SELECT body FROM posts"
run $A deny  "social の表を書く（follows）" "DELETE FROM follows"
run $A deny  "social の表を書く（likes・moderations）" "DELETE FROM likes; DELETE FROM moderations"
[ $fail = 0 ] && echo "全部、期待どおり" || { echo "期待と違う所がある"; exit 1; }
