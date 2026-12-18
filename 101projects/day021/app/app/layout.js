import './globals.css';

export const metadata = { title: '掲示板' };

export default function RootLayout({ children }) {
  return (
    <html lang="ja">
      <body>{children}</body>
    </html>
  );
}
