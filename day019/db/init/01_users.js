// mongosh が初回の起動時に1回だけ実行する（day18 の db/init/01_users.sql に当たる）。db は MONGO_INITDB_DATABASE の bbs

// アプリ用のユーザー。readWrite は、コレクションの読み書きと作成・インデックスの作成まで（day18 の bbs_app より広い。
// MySQL の SELECT/INSERT/UPDATE/DELETE だけに当たる組み込みのロールはない）
db.createUser({ user: 'bbs_app', pwd: 'app-pass', roles: [{ role: 'readWrite', db: 'bbs' }] });

// 練習用の投稿 45 件（day18 の PostSeeder と同じ）。テーブルの定義（CREATE TABLE）なしで、入れた時にコレクションができる
const now = Date.now();
db.posts.insertMany(
  Array.from({ length: 45 }, (_, i) => ({
    name: '名無しさん',
    body: `テスト投稿 ${i + 1}`,
    delete_key_hash: '',
    created_at: new Date(now - (45 - i) * 60_000),
  })),
);
