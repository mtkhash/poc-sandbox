-- day59 ステップ4 (b) expand: 足すだけ。旧版（body）も新版（text）も、このまま読み書きできる
-- 1) NULL を許す列を足す。既定値なしなので表を書き直さず、一瞬で終わる（ACCESS EXCLUSIVE は取るので lock_timeout を付ける）
SET lock_timeout = '1s';
ALTER TABLE posts ADD COLUMN text text;
-- 2) 片方だけに書かれたら、もう片方へ写す。BEFORE トリガーは NOT NULL・CHECK の確かめより前に動くので、
--    新版が text だけで INSERT しても body が埋まり、body の NOT NULL と CHECK も通る
CREATE FUNCTION posts_sync_text() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    NEW.body := COALESCE(NEW.body, NEW.text);
    NEW.text := COALESCE(NEW.text, NEW.body);
  ELSIF NEW.body IS DISTINCT FROM OLD.body THEN
    NEW.text := NEW.body;
  ELSIF NEW.text IS DISTINCT FROM OLD.text THEN
    NEW.body := NEW.text;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER posts_sync_text BEFORE INSERT OR UPDATE ON posts FOR EACH ROW EXECUTE FUNCTION posts_sync_text();
