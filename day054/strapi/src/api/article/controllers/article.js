'use strict';
const { factories } = require('@strapi/strapi');

// day54 ステップ2: 公開の役（トークンなし）は find を許すだけで ?status=draft の下書きまで読めた（124 件、公開版は 123 件）。
// 公開済みの記事を下書きで直している途中の題も漏れる。トークンのない呼び出しでは status を捨て、公開版だけにする
// （トークンの方式の名前は 5.61 では content-api-token。api-token で比べたら、トークンでも下書きが 0 件になった）
const publishedOnly = (ctx) => {
  if (ctx.state.auth?.strategy?.name !== 'content-api-token') delete ctx.query.status;
};

module.exports = factories.createCoreController('api::article.article', () => ({
  async find(ctx) {
    publishedOnly(ctx);
    return super.find(ctx);
  },
  async findOne(ctx) {
    publishedOnly(ctx);
    return super.findOne(ctx);
  },
  // ステップ4: 取り下げ（routes/unpublish.js）。unpublish は entry.unpublish の Webhook を飛ばす
  async unpublish(ctx) {
    await strapi.documents('api::article.article').unpublish({ documentId: ctx.params.id });
    ctx.body = { unpublished: ctx.params.id };
  },
}));
