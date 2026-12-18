// 'use cache' の作り置きの置き場所（day56 ステップ5）。next.config.ts の cacheHandlers.default に登録する。
// インターフェースは node_modules/next/dist/server/lib/cache-handlers/types.d.ts と docs の cacheHandlers.md（Next.js 16.4）。
//
// CACHE_REDIS_URL が空なら、Next.js の既定（この台のメモリの LRU）をそのまま使う。standalone では next.config が
// ビルドの時に固まるので、URL の有無で「登録するか」を分けられない。登録は常にして、起動の時の環境変数でここが選ぶ。
//
// Redis の時は、作り置きの本体と札（タグ）の時刻の両方を Redis に置く。台が何台でも置き場所は1つなので、
// Go の知らせ（/api/revalidate）が1台に届けば、その台の updateTags が Redis の札を書き、ほかの台の get もそれを見る。
const { createDefaultCacheHandler } = require("next/dist/server/lib/cache-handlers/default");

const url = process.env.CACHE_REDIS_URL;
// 1回あたりの待ちの上限。Redis が遅い・止まっている時は、待たずに「ない」として Go を呼んで描く
const TIMEOUT_MS = Number(process.env.CACHE_REDIS_TIMEOUT_MS || 100);

module.exports = url ? redisHandler(url) : createDefaultCacheHandler(50 * 1024 * 1024); // 50MB は Next.js の cacheMaxMemorySize の既定

function redisHandler(url) {
  const { createClient } = require("@redis/client");
  // disableOfflineQueue: つながっていない間の命令を溜めずにすぐ失敗させる（溜めると、戻るまで画面が待つ）
  const client = createClient({
    url,
    disableOfflineQueue: true,
    socket: { connectTimeout: 1000, reconnectStrategy: (n) => Math.min(n * 100, 1000) },
  });
  let lastLog = 0;
  const warn = (msg, err) => {
    // 止まっている間、リクエストごとにログを出さない（1秒に1回まで）
    if (Date.now() - lastLog < 1000) return;
    lastLog = Date.now();
    console.warn(`[cache-handler] ${msg}: ${err?.message ?? err}`);
  };
  client.on("error", (err) => warn("redis", err));
  client.connect().catch((err) => warn("connect", err));

  const withTimeout = (p) => {
    let t;
    return Promise.race([p, new Promise((_, rej) => (t = setTimeout(() => rej(new Error(`${TIMEOUT_MS}ms で時間切れ`)), TIMEOUT_MS)))]).finally(() =>
      clearTimeout(t),
    );
  };
  const entryKey = (k) => `sns:cache:${k}`;
  const tagKey = (t) => `sns:tag:${t}`;
  // 札の期限（day60 ステップ4）。札は「この時刻より前に作った作り置きは使えない」の印で、それまで期限がなく、退会した人の名前がキーに残り続けた。
  // 札が要るのは、札の時刻より前に作った作り置きが残っている間だけ。作り置きは長くても expire（lib/public.ts の 3600 秒）で消えるので、
  // それより長く持てば、札が消えても古い作り置きは出ない。expire がこれを超える作り置きは、set で警告する
  const TAG_TTL_MS = Number(process.env.CACHE_TAG_TTL_S ?? 7200) * 1000;
  const pendingSets = new Map(); // この台で書いている途中の分。同じ台の get は書き終わりを待つ（インターフェースの決まり）

  return {
    async get(cacheKey, softTags) {
      const pending = pendingSets.get(cacheKey);
      if (pending) await pending;
      try {
        const raw = await withTimeout(client.get(entryKey(cacheKey)));
        if (!raw) return undefined;
        const { value, ...meta } = JSON.parse(raw);
        // 札の時刻は、この作り置きの札（tags）と、パスから決まる札（softTags）の両方を見る。1回の往復で読む
        const tags = [...meta.tags, ...softTags];
        const m = client.multi();
        for (const t of tags) m.hGetAll(tagKey(t));
        const states = tags.length ? await withTimeout(m.exec()) : [];
        const now = Date.now();
        let revalidate = meta.revalidate;
        for (const s of states) {
          const expired = Number(s?.expired ?? NaN);
          const stale = Number(s?.stale ?? 0);
          // 既定の handler（tags-manifest.external の areTagsExpired・areTagsStale）と同じ決まり
          if (expired <= now && expired > meta.timestamp) return undefined;
          if (stale > meta.timestamp) revalidate = -1; // 今回は出して、裏で作り直す
        }
        const bytes = Buffer.from(value, "base64");
        return {
          ...meta,
          revalidate,
          value: new ReadableStream({
            start(c) {
              c.enqueue(new Uint8Array(bytes));
              c.close();
            },
          }),
        };
      } catch (err) {
        // 読めない時は「ない」に倒す。札の時刻が読めない作り置きを出すと、消したはずの古いものを出しうるので、本体だけ読めても出さない。
        // Next.js は get を try で包まないので、ここで投げると画面がエラーになる
        warn("get", err);
        return undefined;
      }
    },

    async set(cacheKey, pendingEntry) {
      let done = () => {};
      pendingSets.set(cacheKey, new Promise((r) => (done = r)));
      try {
        const entry = await pendingEntry;
        if (entry.expire === 0) return; // 毎回作り直す分は置かない（既定の handler と同じ）
        if (entry.expire * 1000 > TAG_TTL_MS) warn("set", new Error(`expire ${entry.expire}s が札の期限 ${TAG_TTL_MS / 1000}s より長い`));
        const bytes = Buffer.from(await new Response(entry.value).arrayBuffer());
        const { value: _, ...meta } = entry;
        // 消すのは Redis の期限に任せる（Next.js は消しに来ない）
        await withTimeout(client.set(entryKey(cacheKey), JSON.stringify({ ...meta, value: bytes.toString("base64") }), { PX: Math.max(1, entry.expire * 1000) }));
      } catch (err) {
        warn("set", err); // 置けなくても画面は出ている。次の読みが作り直す
      } finally {
        done();
        pendingSets.delete(cacheKey);
      }
    },

    // 札は get の中で毎回 Redis から読むので、リクエストの始めに手元の写しを更新しない
    async refreshTags() {},

    // Infinity を返すと、パスの札（softTags）を get に渡してくれる。get がまとめて Redis で見る
    async getExpiration() {
      return Infinity;
    },

    async updateTags(tags, durations) {
      const now = Date.now();
      const m = client.multi();
      for (const t of tags) {
        if (durations) {
          // revalidateTag(tag, { expire }) の形。今から古い扱いにし、expire 秒後に使えなくする
          const f = { stale: String(now) };
          if (durations.expire !== undefined) f.expired = String(now + durations.expire * 1000);
          m.hSet(tagKey(t), f);
          m.pExpire(tagKey(t), (durations.expire ?? 0) * 1000 + TAG_TTL_MS);
        } else {
          m.hSet(tagKey(t), { expired: String(now) }); // updateTag・引数1つの revalidateTag。すぐ使えなくする
          m.pExpire(tagKey(t), TAG_TTL_MS);
        }
      }
      try {
        await withTimeout(m.exec());
      } catch (err) {
        // ここで失敗すると、どの台も古い作り置きを出し続ける（lib/public.ts の revalidate の秒数まで）。いちばん困る失敗なので毎回ログに出す
        console.error(`[cache-handler] 札を消せませんでした tags=${tags.join(",")}: ${err?.message ?? err}`);
      }
    },
  };
}
