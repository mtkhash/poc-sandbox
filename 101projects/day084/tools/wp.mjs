// WordPress の REST API で、Markdown の記事を下書きとして送る（day84 ステップ2）
// 認証はアプリパスワード（Basic）。WP_USER・WP_APP_PASSWORD で受ける。WP_URL の既定は手元の http://localhost:8084
// 使い方: node tools/wp.mjs sync posts/x.md [--html] | get <id>
//   --html を付けると Markdown を HTML に変換してから送る（付けなければ Markdown のまま）
import { readPost, writeId } from './post.mjs';
import { marked } from 'marked';

const { WP_URL = 'http://localhost:8084', WP_USER, WP_APP_PASSWORD } = process.env;
const auth = 'Basic ' + Buffer.from(`${WP_USER}:${WP_APP_PASSWORD}`).toString('base64');

async function call(method, path, body) {
  const t0 = performance.now();
  const res = await fetch(`${WP_URL}/wp-json/wp/v2${path}`, {
    method, headers: { Authorization: auth, 'Content-Type': 'application/json' }, body: body && JSON.stringify(body),
  });
  return { status: res.status, json: await res.json(), ms: Math.round(performance.now() - t0) };
}

// カテゴリの名前を WP の ID にする（なければ作る）
async function categoryIds(names) {
  const ids = [];
  for (const name of names) {
    const found = (await call('GET', `/categories?search=${encodeURIComponent(name)}`)).json.find((c) => c.name === name);
    ids.push(found ? found.id : (await call('POST', '/categories', { name })).json.id);
  }
  return ids;
}

const [cmd, arg, flag] = process.argv.slice(2);
if (cmd === 'sync') {
  const post = readPost(arg);
  const content = flag === '--html' ? marked.parse(post.body) : post.body;
  const body = { title: post.title, content, status: 'draft', categories: await categoryIds(post.categories) };
  const id = post.meta.wp_id;
  // WP の REST は、作るのも直すのも POST（/posts と /posts/{id}）。PUT・PATCH も受ける
  const r = await call('POST', id ? `/posts/${id}` : '/posts', body);
  if (!id && r.status === 201) writeId(arg, 'wp_id', r.json.id);
  console.log(id ? 'UPDATE' : 'CREATE', r.status, `posts/${r.json.id ?? ''}`, `${r.ms}ms`, r.json.code ?? '');
} else if (cmd === 'get') {
  const r = await call('GET', `/posts/${arg}?context=edit`);
  console.log(JSON.stringify({ status: r.status, raw: r.json.content?.raw, rendered: r.json.content?.rendered, link: r.json.link }, null, 2));
}
