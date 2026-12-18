'use strict';

// day54 ステップ3: 予約公開。Strapi 5 の予約（Releases）は有料のライセンス（silver・gold）だけで、無料版では使えない。
// 1分ごとに「publishAt を過ぎた下書き」を探して公開する。公開すると entry.publish の Webhook が B・C に飛ぶ（ステップ2）
module.exports = {
  publishScheduled: {
    options: { rule: process.env.DAY54_CRON_RULE ?? '0 * * * * *' },   // 秒 分 時 日 月 曜日。既定は毎分 0 秒
    async task({ strapi }) {
      try { await publishDue(strapi); } catch (e) { strapi.log.error(`scheduled publish failed: ${e.stack}`); }
    },
  },
};

async function publishDue(strapi) {
      const docs = strapi.documents('api::article.article');
      const due = await docs.findMany({ status: 'draft', filters: { publishAt: { $lte: new Date().toISOString() } }, fields: ['documentId', 'title', 'publishAt'] });
      for (const d of due) {
        // 先に publishAt を消してから公開する（消さないと、公開版を直した後に毎分公開し直してしまう）
        await docs.update({ documentId: d.documentId, data: { publishAt: null } });
        await docs.publish({ documentId: d.documentId });
        strapi.log.info(`scheduled publish: ${d.title} (予定 ${d.publishAt}、遅れ ${Date.now() - new Date(d.publishAt)}ms)`);
      }
}
