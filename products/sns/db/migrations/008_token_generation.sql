-- 止めたらすぐ効く（day32 ステップ4）。アクセストークン（JWT）に、出した時の世代（gen）を入れ、DB の世代と違えば期限内でも断る。
-- リセットなどで世代を1つ進めると、それより前に出したトークンは次のリクエストから断られる。
-- 時刻（この時刻より前に出したものは断る）で比べると、JWT の iat は秒の単位で、リセットと同じ秒にログインし直した新しいトークンも断られた
ALTER TABLE users ADD COLUMN token_generation integer NOT NULL DEFAULT 0;
