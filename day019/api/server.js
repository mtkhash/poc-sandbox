import express from 'express';
import { MongoClient } from 'mongodb';

// 起動時に1回だけつなぎ、プロセスが生きている間ずっと使い回す（MongoClient が接続プールを持つ）。
// day17 の PHP-FPM はリクエストのたびに PDO でつないでいた
const client = new MongoClient(process.env.MONGO_URL);
await client.connect();
const posts = client.db().collection('posts');

const app = express();

// 一覧。HTML ではなく JSON を返す（描画はブラウザ側の React に任せる。ステップ3）
app.get('/api/posts', async (req, res) => {
  const list = await posts
    .find({}, { projection: { delete_key_hash: 0 } })   // 何も書かないと、削除キーのハッシュまで返る（day18 の select と同じ注意）
    .sort({ _id: -1 })
    .limit(20)
    .toArray();
  res.json(list);
});

app.listen(3000, () => console.log('listening on 3000'));
