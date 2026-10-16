// mongosh が初回の起動時に1回だけ実行する（day18 の db/init/01_users.sql に当たる）。db は MONGO_INITDB_DATABASE の bbs

// アプリ用のロール。組み込みの readWrite は drop（コレクションの削除）までできて、消すと $jsonSchema の検証も一緒に消え、
// 次の insert で検証なしのコレクションが勝手にできた（ステップ2）。day18 の bbs_app と同じく、読み書きだけにする
db.createRole({
  role: 'bbsApp',
  privileges: [{ resource: { db: 'bbs', collection: 'posts' }, actions: ['find', 'insert', 'update', 'remove'] }],
  roles: [],
});
db.createUser({ user: 'bbs_app', pwd: 'app-pass', roles: [{ role: 'bbsApp', db: 'bbs' }] });
