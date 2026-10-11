import { useState } from 'react'

// day12: Sentryに届くかを確かめるための、わざと例外を起こすボタン（表示する条件は sentry.ts の showSentryTest）
export function SentryTest() {
  const [renderError, setRenderError] = useState(false)

  // 描画中の例外は、Reactのエラーバウンダリ（main.tsx の Sentry.ErrorBoundary）が受け止めて代わりの画面を出す
  if (renderError) {
    throw new Error('Sentryテスト: 描画中の例外')
  }

  return (
    <section className="sentry-test">
      <h2>Sentryテスト</h2>
      <button
        type="button"
        onClick={() => {
          // イベントハンドラの例外はエラーバウンダリでは捕まらない（画面は壊れない）。
          // Sentryはwindowのerrorイベントで拾う
          throw new Error('Sentryテスト: イベントハンドラの例外')
        }}
      >
        イベントハンドラで例外
      </button>
      <button type="button" onClick={() => setRenderError(true)}>
        描画中に例外
      </button>
    </section>
  )
}
