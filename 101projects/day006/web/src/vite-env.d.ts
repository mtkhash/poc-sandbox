// import.meta.env に足した変数の型（何も書かないと any になる）
interface ImportMetaEnv {
  // day12: SentryのDSN。未設定ならビルド時に undefined か空文字になる
  readonly VITE_SENTRY_DSN?: string
}
