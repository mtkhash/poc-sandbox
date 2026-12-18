-- unchecked の判定し直し（day67 ステップ3）。AI を呼べずに判定せずに載せた投稿を、係が後で判定し直す。
-- 係は行を「借りる」（lease_until まで）だけですぐコミットし、Claude を待つ間は DB の接続もロックも持たない。
-- 係が途中で落ちても、期限が過ぎれば別の台が拾い直す。attempts が上限に届いた行は、係はあきらめて人の確認に回す
ALTER TABLE moderations DROP CONSTRAINT moderations_verdict_check;
ALTER TABLE moderations ADD CONSTRAINT moderations_verdict_check CHECK (verdict IN ('ok', 'review', 'unchecked', 'block'));
ALTER TABLE moderations
  ADD COLUMN attempts    int         NOT NULL DEFAULT 0,
  ADD COLUMN lease_until timestamptz,
  ADD COLUMN checked_at  timestamptz;
-- 載せた後に block と分かった投稿は、消さずに隠す（書いた本人には見える。人が確かめて戻せる）
ALTER TABLE posts ADD COLUMN hidden_at timestamptz;
