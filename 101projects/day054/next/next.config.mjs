// C（SOURCE=strapi）と D（SOURCE=wp）で同じコードを使い、ビルドの出力先だけ分ける（同じフォルダを2つのコンテナで共有するため）
export default {
  cacheComponents: true,
  partialPrefetching: true,   // 付けないと next start が警告を出す（day21 と同じ）
  trailingSlash: true,   // A・B と同じく /news/ の形。既定では /news/ が /news へ 308 になる
  distDir: process.env.NEXT_DIST ?? '.next',
};
