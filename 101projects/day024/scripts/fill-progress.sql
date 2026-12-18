-- 本番の Supabase（クラウド）の進捗に、day13〜24 のうち「データが入っていない日」だけを足す。
-- ユーザーが流す（Claude は本番の接続の情報を読めない）。day13 のステップ7の tracker_editor（days の自分の行を読む・変えるだけ）で
--   psql "<tracker_editor の接続文字列>" -f day024/scripts/fill-progress.sql
-- のように流すか、Supabase の SQL Editor に貼る。
--
-- 守り:
--   - 内容が空で未着手の行だけを変える（すでに何か書いた日は変えない）
--   - 自分の行だけ（利用者 id は day13 のマイグレーションにある値。tracker_editor なら RLS でも絞られる）
--   - 行は作らない（day13 で101行を入れてある。tracker_editor は INSERT できない）

-- ① 流す前に、今の状態を見る（読むだけ）
select day, status, title from public.days
where user_id = '0b78871c-dcfc-4b05-89d0-003a78006e36' and day between 13 and 24
order by day;

-- ② 足す。変えた行を表示し、まとめて確定する
begin;

update public.days as d
set title = v.title, status = 'done', notes = v.notes
from (values
  (13, 'day1トラッカーのDB化（Supabase / Firebase + GitHubログイン）', 'GRANTとRLS・Firestoreのルール。ブラウザからDBを直接読み書きし、守りをDBに書く'),
  (14, '掲示板API + OpenAPI（仕様が先・Go + PostgreSQL）', 'oapi-codegen・kin-openapiの検証・Postmanのモックとテスト・oasdiff。仕様を変えた時にどこで気づけるか'),
  (15, 'CGI（Perl）の掲示板（Webスタックの変遷 1）', 'Apache + mod_cgid。リクエストを自分で読む・flock・XSS・CSRF・1リクエスト1プロセスの遅さ'),
  (16, 'LAMPの掲示板（Webスタックの変遷 2）', 'Apache + mod_php + MySQL。SQLインジェクション・セッションとCSRFトークン・文字コード'),
  (17, 'LEMPの掲示板（Webスタックの変遷 3）', 'nginx + PHP-FPM + MySQL。FastCGI・502/504・fastcgi_cache・止めずに入れ替える'),
  (18, 'MVCフレームワーク（Webスタックの変遷 4: Laravel/Rails/Django）', '規約で減る量と増える暗黙の魔法。Laravelの1リクエストの通り道を読む'),
  (19, 'MEAN / MERN の掲示板（Webスタックの変遷 5）', 'Express + MongoDB + React。描画とエスケープがブラウザへ。NoSQLインジェクション・CSRF'),
  (20, 'Jamstack の掲示板（Webスタックの変遷 6: Astro）', 'ビルドの時にHTMLを作り静的に配る。Reactの島・再ビルドと古さ・Cloudflare Pages'),
  (21, 'サーバーレス・エッジ＋BaaS の掲示板（Webスタックの変遷 7: Next.js + Supabase）', 'Server ComponentとServer Actions、作り置きと作り直し、DBの関数とRLS、Vercel'),
  (22, 'フルスタック TypeScript の掲示板（Webスタックの変遷 8: T3）', 'Next.js + tRPC + Prisma。型が画面まで届く範囲と、型で止まらないもの。PrismaとDrizzle'),
  (23, '認証・認可（セッション・JWT・GitHub の OAuth）', 'Goの掲示板APIに認証と認可。ログアウトや権限の変更が効くまで、仕様のsecurityを既定で閉じる'),
  (24, 'day1 トラッカーの React 化（Vite + React + TypeScript）', 'innerHTMLの作り直しと仮想DOMを比べる。1マスの保存で107個と4か所、フォーカスが残る')
) as v(day, title, notes)
where d.user_id = '0b78871c-dcfc-4b05-89d0-003a78006e36'
  and d.day = v.day
  and d.title = ''
  and d.status = 'not_started'
returning d.day, d.status, d.title;

commit;
