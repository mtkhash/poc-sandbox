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
