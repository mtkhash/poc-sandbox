import { isUtf8 } from 'node:buffer';
import { randomBytes, scrypt, timingSafeEqual } from 'node:crypto';
import { promisify } from 'node:util';
import express from 'express';
import { MongoClient, ObjectId } from 'mongodb';

const scryptAsync = promisify(scrypt);

// 起動時に1回だけつなぎ、プロセスが生きている間ずっと使い回す（MongoClient が接続プールを持つ）。
// day17 の PHP-FPM はリクエストのたびに PDO でつないでいた
const client = new MongoClient(process.env.MONGO_URL);
await client.connect();
const posts = client.db().collection('posts');

const PAGE_SIZE = 20;
const BUILD_HOOK_URL = process.env.BUILD_HOOK_URL;   // day20: 投稿・削除のたびに、ページを作り直すよう頼む
const MAX_BODY_BYTES = 10_000;   // day17 と同じ 10KB
const OBJECT_ID = /^[0-9a-f]{24}$/;

const app = express();
app.disable('x-powered-by');   // 既定では X-Powered-By: Express を付ける

// JSON の本文を読んで req.body に入れる。Laravel は自動だったが、Express は書かないと req.body が undefined。
// 既定の上限は 100KB なので、day17 と同じ 10KB にする（超えると 413）。
// 不正な UTF-8 のバイトは、エラーにならず U+FFFD（�）に置き換わって保存されたので、文字列にする前の生のバイトを確かめる
app.use(express.json({
  limit: MAX_BODY_BYTES,
  verify: (req, res, buf) => { if (!isUtf8(buf)) throw new Error('not utf-8'); },
}));

// 一覧。HTML ではなく JSON を返す（描画はブラウザ側の React に任せる。ステップ3）
// ?before=<_id> で「この投稿より古い」20件（day17 の ?before=ID と同じキーセットページング）。おかしな値は無視して最新を出す
app.get('/api/posts', async (req, res) => {
  const before = req.query.before;
  const filter = typeof before === 'string' && OBJECT_ID.test(before) ? { _id: { $lt: new ObjectId(before) } } : {};
  const list = await posts
    .find(filter, { projection: { delete_key_hash: 0 } })   // 書かないと、削除キーのハッシュまで返る（day18 の select と同じ注意）
    .sort({ _id: -1 })
    .limit(PAGE_SIZE + 1)   // 1件多く読み、次のページがあるかを知る
    .toArray();
  const hasNext = list.length > PAGE_SIZE;
  const page = list.slice(0, PAGE_SIZE);
  res.json({ posts: page, next: hasNext ? page.at(-1)._id : null });
});

app.post('/api/posts', async (req, res) => {
  const errors = {};
  const name = text(req.body?.name, 'name', 30, errors) || '名無しさん';
  const body = text(req.body?.body, 'body', 500, errors);
  const deleteKey = text(req.body?.delete_key, 'delete_key', 16, errors);
  if (!body && !errors.body) errors.body = '本文を入れてください';
  if (Object.keys(errors).length) return res.status(422).json({ errors });

  const { insertedId } = await posts.insertOne({
    name,
    body: body.replace(/\r\n?/g, '\n'),   // CRLF を LF に（day17 と同じ）
    // 削除キーが空なら '' を入れ、消せない投稿にする（day18 と同じ）
    delete_key_hash: deleteKey ? await hashKey(deleteKey) : '',
    created_at: new Date(),
  });
  res.status(201).json({ _id: insertedId });
  requestBuild();
});

app.delete('/api/posts/:id', async (req, res) => {
  const id = req.params.id;
  const key = req.body?.delete_key;
  const post = OBJECT_ID.test(id) ? await posts.findOne({ _id: new ObjectId(id) }) : null;
  // 「投稿がない」と「削除キーが違う」は言い分けない（day17 と同じ）
  if (!post || typeof key !== 'string' || !(await verifyKey(key, post.delete_key_hash))) {
    return res.status(403).json({ errors: { delete: '記事か削除キーが違います' } });
  }
  await posts.deleteOne({ _id: post._id });
  res.status(204).end();
  requestBuild();
});

// どのルートにも当たらなかったもの。Express の既定は HTML（Cannot GET /x）なので、JSON で返す
app.use((req, res) => res.status(404).json({ errors: { request: '見つかりません' } }));

// 引数が4つのミドルウェアがエラー用。Express の既定は HTML で、NODE_ENV が production でないとスタックトレースを出す
app.use((err, req, res, next) => {
  if (err.type === 'entity.too.large') return res.status(413).json({ errors: { request: '本文が大きすぎます' } });
  if (err.type === 'entity.verify.failed') return res.status(400).json({ errors: { request: '文字コードが正しくありません' } });
  if (err.type === 'entity.parse.failed') return res.status(400).json({ errors: { request: 'JSON が読めません' } });
  console.error(err);   // 中身はログにだけ出し、利用者には返さない
  res.status(500).json({ errors: { request: 'サーバーでエラーが起きました' } });
});

app.listen(3000, () => console.log('listening on 3000'));

// 応答を返した後に投げっぱなしで呼ぶ。ビルドフックが止まっていても、投稿そのものは成功させる
function requestBuild() {
  if (!BUILD_HOOK_URL) return;
  fetch(BUILD_HOOK_URL, { method: 'POST' }).catch((err) => console.error('build hook:', err.message));
}

// 文字の項目を確かめる。Laravel の validate() が自動でやっていた分を、1つずつ書く
function text(value, field, max, errors) {
  if (value === undefined || value === null) return '';
  // {"$ne": ""} や配列も JSON なら届く（MySQL の列と違い、DB は型を問わずに入れてしまう）
  if (typeof value !== 'string') { errors[field] = '文字で入れてください'; return ''; }
  // JSON の "\ud800" のような片割れのサロゲートは、UTF-8 にできない（day17 の UTF-8 の確かめに当たる）
  if (!value.isWellFormed()) { errors[field] = '文字コードが正しくありません'; return ''; }
  const v = value.trim();   // 全角スペース（U+3000）も取る
  // .length は UTF-16 の数（絵文字は 2）。Laravel の max（mb_strlen）と同じく、文字の数で数える
  if ([...v].length > max) errors[field] = `${max}文字以内にしてください`;
  return v;
}

// 削除キーのハッシュ。Laravel の Hash::make は bcrypt だが、Node.js は標準の scrypt を使う（パッケージを足さずに済む）
async function hashKey(key) {
  const salt = randomBytes(16);
  const hash = await scryptAsync(key, salt, 32);
  return `${salt.toString('hex')}:${hash.toString('hex')}`;
}

async function verifyKey(key, stored) {
  if (!stored) return false;   // 空のハッシュは消せない投稿
  const [salt, hash] = stored.split(':').map((h) => Buffer.from(h, 'hex'));
  const actual = await scryptAsync(key, salt, hash.length);
  return timingSafeEqual(actual, hash);   // 比べる時間で、どこまで合っているかを漏らさない
}
