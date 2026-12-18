type Props = {
  onReset: () => void
}

// day12: 描画中に例外が起きた時に、App の代わりに出す画面（main.tsx の Sentry.ErrorBoundary）。
// これがないと、Reactは画面全体を消す（真っ白になる）
export function ErrorFallback({ onReset }: Props) {
  return (
    <main>
      <h1>URL短縮</h1>
      <p className="error" role="alert">
        画面の表示中にエラーが起きました。
      </p>
      <button type="button" onClick={onReset}>
        もう一度表示する
      </button>
    </main>
  )
}
