module.exports = ({ env }) => ({
  host: env('HOST', '0.0.0.0'),
  port: env.int('PORT', 1337),
  app: {
    keys: env.array('APP_KEYS'),
  },
  // day54 ステップ3: 予約公開の cron（config/cron-tasks.js）
  // env.bool は 'true' の時だけ真で、DAY54_CRON=1 は false になって動かなかった
  cron: { enabled: env('DAY54_CRON') === '1', tasks: require('./cron-tasks') },
  webhooks: {
    populateRelations: env.bool('WEBHOOKS_POPULATE_RELATIONS', false),
  },
});
