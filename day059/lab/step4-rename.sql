-- day59 ステップ4 (a): 一度に名前を変える。旧版（body を読む Go）が残っている間、その SQL は全部失敗する
ALTER TABLE posts RENAME COLUMN body TO text;
