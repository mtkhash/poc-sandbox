'use strict';

const fs = require('node:fs');
const path = require('node:path');

module.exports = {
  register() {},

  // 起動の時（day54 ステップ1）:
  // 1. 公開の役（Public。ログインしない読者）に、記事の find・findOne だけを許す。既定は何も読めない
  // 2. 記事が 0 件なら、/seed/seed.json（gen.mjs）の 120 本を公開済みで入れ、IR には PDF を添付する
  async bootstrap({ strapi }) {
    const role = await strapi.db.query('plugin::users-permissions.role').findOne({ where: { type: 'public' } });
    for (const action of ['api::article.article.find', 'api::article.article.findOne']) {
      const has = await strapi.db.query('plugin::users-permissions.permission').findOne({ where: { action, role: role.id } });
      if (!has) await strapi.db.query('plugin::users-permissions.permission').create({ data: { action, role: role.id } });
    }

    await tokens(strapi);
    await webhooks(strapi);

    const seedDir = '/seed';
    const docs = strapi.documents('api::article.article');
    if ((await docs.count({})) > 0 || !fs.existsSync(`${seedDir}/seed.json`)) return;
    const articles = JSON.parse(fs.readFileSync(`${seedDir}/seed.json`, 'utf8'));
    const upload = strapi.plugin('upload').service('upload');
    for (const a of articles) {
      let attachment = null;
      if (a.pdf) {
        const filepath = path.join(seedDir, 'pdf', a.pdf);
        const [file] = await upload.upload({
          data: {},
          files: { filepath, originalFilename: a.pdf, mimetype: 'application/pdf', size: fs.statSync(filepath).size },
        });
        attachment = file.id;
      }
      await docs.create({
        data: { title: a.title, slug: a.slug, category: a.category, date: a.date, body: a.paragraphs.join('\n\n'), attachment },
        status: 'published',
      });
    }
    strapi.log.info(`seeded ${articles.length} articles`);
  },
};

// day54 ステップ2: 書き込み用（測るスクリプト）と、読むだけ（Next.js のプレビュー）の API トークン。
// 生のトークンは作った時にしか返らない（DB には HMAC と暗号化した値）ので、/out（data/out。git の外）に書く
async function tokens(strapi) {
  const file = '/out/strapi-tokens.json';
  if (fs.existsSync(file)) return;
  const svc = strapi.service('admin::api-token');
  const out = {};
  for (const [name, type] of [['day54-writer', 'full-access'], ['day54-preview', 'read-only']]) {
    const t = await svc.create({ name, type, kind: 'content-api', lifespan: null, description: 'day54' });
    out[name] = t.accessKey;
  }
  fs.writeFileSync(file, JSON.stringify(out));
  strapi.log.info(`wrote ${file}`);
}

// day54 ステップ2: 公開・取り下げ・削除を B のビルドフックと C の作り置きの受け口に知らせる。
// DAY54_WEBHOOKS=1 の時だけ（知らせがない時に何が起きるかを先に測るため）。
// 起動の後に DB へ足した Webhook は、runner にも足さないと送られない（管理画面のコントローラーと同じ）
async function webhooks(strapi) {
  if (process.env.DAY54_WEBHOOKS !== '1') return;
  const store = strapi.get('webhookStore');
  const have = new Set((await store.findWebhooks()).map((w) => w.name));
  const events = ['entry.publish', 'entry.unpublish', 'entry.delete'];
  const hooks = [
    { name: 'B astro build', url: 'http://astro-hook:9000/hook', headers: {} },
    { name: 'C next revalidate', url: 'http://next-strapi:3000/api/revalidate/', headers: { 'x-revalidate-secret': 'local-revalidate-secret' } },
  ];
  for (const h of hooks) {
    if (have.has(h.name)) continue;
    const w = await store.createWebhook({ ...h, events, isEnabled: true });
    strapi.get('webhookRunner').add(w);
    strapi.log.info(`webhook ${h.name} -> ${h.url}`);
  }
}
