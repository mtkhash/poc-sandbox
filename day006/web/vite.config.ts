import { sentryVitePlugin } from '@sentry/vite-plugin'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// 開発中のAPIの転送先（docker composeのapiは127.0.0.1:8081に公開している。go run . なら API_TARGET=http://localhost:8080）
const apiTarget = process.env.API_TARGET ?? 'http://localhost:8081'

// day12: ソースマップをSentryにアップロードするための認証トークン（秘密）。Dockerのビルドではビルド用のシークレットから渡る（web/Dockerfile）。
// ないとき（CI・手元の npm run build）は、ソースマップを作らず、アップロードもしない
const sentryAuthToken = process.env.SENTRY_AUTH_TOKEN
// day12: リリース名（コミットSHA）。Dockerのビルド引数から渡る（compose.yaml）
const sentryRelease = process.env.SENTRY_RELEASE
// 渡されなかった時も、Dockerfileの ARG SENTRY_RELEASE="" で「空の環境変数」として存在する。プラグインが呼ぶ sentry-cli は
// この環境変数を自分でも読み、空のリリース名（--release ''）でアップロードしようとして失敗するので、消しておく
if (!sentryRelease) delete process.env.SENTRY_RELEASE

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    // ビルド後のJSとソースマップに同じDebug IDを埋め込み、ソースマップをSentryにアップロードする。
    // Sentryはイベントのスタックトレースに付いたDebug IDで、対応するソースマップを探す
    sentryVitePlugin({
      disable: !sentryAuthToken,
      authToken: sentryAuthToken,
      org: 'mtkhash',
      project: 'javascript-react',
      sourcemaps: {
        // アップロードしたら消す。消さないと dist/ ごとnginxのイメージに入り、元のソースが誰でも読める
        filesToDeleteAfterUpload: ['./dist/**/*.map'],
      },
      // リリース（ステップ5）: ビルド引数の SENTRY_RELEASE（コミットSHA）をリリース名にして、Sentryにリリースを作り、
      // JSにも埋め込む（SDKはそれを読んでイベントに release を付ける）。名前を明示するのは、既定ではgitから推測するが、
      // Dockerのビルド（コンテキストは web/）には .git がないため。
      // setCommits（コミットの紐付け）は、SentryのGitHub連携が要るので止める。deploy（デプロイの記録）も使わない。
      // SENTRY_RELEASE がない時は、リリースを作らない（推測に失敗して空のリリース名になり、ソースマップのアップロードごと失敗する）
      release: sentryRelease
        ? { name: sentryRelease, setCommits: false, deploy: false }
        : { create: false, inject: false },
      // 既定では、プラグイン自身のエラーや所要時間をSentry社に送る
      telemetry: false,
    }),
  ],
  build: {
    // hidden: ソースマップ（.map）は作るが、JSの末尾に「//# sourceMappingURL=...」を書かない（ブラウザに場所を教えない）
    sourcemap: sentryAuthToken ? 'hidden' : false,
  },
  // day12: .env は day006/ に1つだけ置き、Composeと共有する（VITE_SENTRY_DSN）。Viteは VITE_ で始まる変数だけをブラウザ側に渡す。
  // Dockerのビルド（コンテキストは web/）には .env が入らないので、ビルド引数の VITE_SENTRY_DSN（環境変数）が使われる
  envDir: '..',
  server: {
    // ブラウザからは同じオリジン（localhost:5173）へのリクエストに見えるので、CORSの設定が要らない
    proxy: {
      '/api': apiTarget,
      // 短縮URL（/ + 英数字6文字）もAPIに転送してリダイレクトさせる。
      // ^ で始まるキーは正規表現として扱われる。/src/... などViteのファイルとは形が違うので衝突しない
      '^/[0-9A-Za-z]{6}$': apiTarget,
    },
  },
})
