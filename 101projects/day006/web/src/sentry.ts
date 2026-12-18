import * as Sentry from '@sentry/react'

// day12: Sentry（エラー監視）。DSNはビルド時に埋め込む（Composeならビルド引数、開発サーバーなら day006/.env）。
// 空ならinitしない。enabled: false でも計装（fetchやクリックの監視）は動いてしまうので、呼ばないのが一番軽い
const dsn = import.meta.env.VITE_SENTRY_DSN

if (dsn) {
  Sentry.init({
    dsn,
    // npm run dev なら development、vite build なら production（Viteのモード）
    environment: import.meta.env.MODE,
    // トレース（ステップ7）: ページの読み込みと、その間の fetch をspanにする。同じオリジンへの fetch（/api/...）には
    // sentry-trace・baggage ヘッダーが付き、apiのトランザクションが同じトレースの続きになる。学習用なので全部送る（1.0）
    integrations: [Sentry.browserTracingIntegration()],
    tracesSampleRate: 1.0,
    // 送る個人情報を絞る。v11で sendDefaultPii はなくなり dataCollection になった。各項目の既定は true（集める）で、
    // userInfo が true だとSentryのサーバーが通信元のIPアドレス（と、そこから推定した地域）をイベントに付ける。
    // false にすると、IPを付けないようSentryに伝える（infer_ip: "never"）
    dataCollection: {
      userInfo: false,
    },
  })
}

// わざと例外を起こすボタン（SentryTest.tsx）を出すか。開発サーバー（npm run dev）か、URLに ?sentry-test を付けた時だけ。
// ビルド後（minifyされたJS）のスタックトレースも見たいので（ステップ3）、本番ビルドでも出せるようにしている
export const showSentryTest =
  import.meta.env.DEV || new URLSearchParams(window.location.search).has('sentry-test')
