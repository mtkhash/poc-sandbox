export const metadata = { title: 'Example Holdings' };

export default function RootLayout({ children }) {
  return (
    <html lang="ja">
      <head><link rel="stylesheet" href="/site.css" /></head>
      <body>
        <header><a href="/" className="logo">Example Holdings</a><nav><a href="/news/">ニュース</a><a href="/ir/">IR</a><a href="/contact/">お問い合わせ</a></nav></header>
        <main>{children}</main>
        <footer>© Example Holdings（架空の会社）</footer>
      </body>
    </html>
  );
}
