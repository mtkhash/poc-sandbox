// Sentryの初期化は、ほかのモジュールより先に読み込む（読み込み中に起きた例外も拾えるように）
import './sentry'
import * as Sentry from '@sentry/react'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { ErrorFallback } from './ErrorFallback.tsx'

createRoot(document.getElementById('root')!, {
  // React 19では、描画中の例外をここで受け取れる。エラーバウンダリの外で起きた（画面全体が消える）例外は onUncaughtError に来る。
  // エラーバウンダリが受け止めた例外（onCaughtError）は、Sentry.ErrorBoundary が自分で送るので、ここでは送らない（二重になる）
  onUncaughtError: Sentry.reactErrorHandler(),
  // ハイドレーションの不一致など、Reactが自分で立て直した例外
  onRecoverableError: Sentry.reactErrorHandler(),
}).render(
  <StrictMode>
    {/* 描画中に例外が起きても画面を真っ白にせず、代わりの画面を出す */}
    <Sentry.ErrorBoundary fallback={({ resetError }) => <ErrorFallback onReset={resetError} />}>
      <App />
    </Sentry.ErrorBoundary>
  </StrictMode>,
)
