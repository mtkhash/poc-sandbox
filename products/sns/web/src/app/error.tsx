"use client";

// ページを描いている途中の失敗（Go につながらない・Go の 5xx など）を受ける。
// サーバーの例外の中身はブラウザに届かず、digest（サーバーのログと突き合わせる番号）だけが届く
export default function ErrorPage({ error, retry }: { error: unknown; retry: () => void }) {
  const digest = error instanceof Error && "digest" in error ? String(error.digest) : undefined;
  return (
    <section className="card">
      <h1>いま表示できません</h1>
      <p>サーバーにつながりにくくなっています。時間をおいて、もう一度試してください。</p>
      {digest && <p className="muted">問い合わせ番号: {digest}</p>}
      <button onClick={() => retry()}>もう一度</button>
    </section>
  );
}
