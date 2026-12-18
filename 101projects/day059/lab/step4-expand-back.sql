-- day59 ステップ4 (b) を逆向きに（text → body）。step4-expand.sql の名前を入れ替えたもの
SET lock_timeout = '1s';
ALTER TABLE posts ADD COLUMN body text;
CREATE FUNCTION posts_sync_body() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    NEW.text := COALESCE(NEW.text, NEW.body);
    NEW.body := COALESCE(NEW.body, NEW.text);
  ELSIF NEW.text IS DISTINCT FROM OLD.text THEN
    NEW.body := NEW.text;
  ELSIF NEW.body IS DISTINCT FROM OLD.body THEN
    NEW.text := NEW.body;
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER posts_sync_body BEFORE INSERT OR UPDATE ON posts FOR EACH ROW EXECUTE FUNCTION posts_sync_body();
