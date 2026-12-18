'use strict';

// day54 ステップ4: 公開の取り下げ。Strapi 5 の REST には unpublish の口がない（/actions/unpublish は 405）。
// 管理画面の口を使わずに測るため、トークン（full-access）で呼べる口を足す。公開の役には許していない
module.exports = {
  routes: [
    { method: 'POST', path: '/articles/:id/unpublish', handler: 'article.unpublish' },
  ],
};
