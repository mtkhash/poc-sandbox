// posts コレクションを、DB 側の検証（$jsonSchema）付きで作る。書かなければ、何を入れても通る（ステップ2）。
// day18 の CREATE TABLE（VARCHAR(30)・NOT NULL）に当たるものを、後から足す形
db.createCollection('posts', {
  validator: {
    $jsonSchema: {
      bsonType: 'object',
      required: ['name', 'body', 'delete_key_hash', 'created_at'],
      additionalProperties: false,   // 書いた項目以外は入れさせない（打ち間違いの項目名も弾く）
      properties: {
        _id: { bsonType: 'objectId' },
        name: { bsonType: 'string', minLength: 1, maxLength: 30 },
        body: { bsonType: 'string', minLength: 1, maxLength: 500 },
        delete_key_hash: { bsonType: 'string' },
        created_at: { bsonType: 'date' },
      },
    },
  },
});

// 練習用の投稿 45 件（day18 の PostSeeder と同じ）
const now = Date.now();
db.posts.insertMany(
  Array.from({ length: 45 }, (_, i) => ({
    name: '名無しさん',
    body: `テスト投稿 ${i + 1}`,
    delete_key_hash: '',
    created_at: new Date(now - (45 - i) * 60_000),
  })),
);
