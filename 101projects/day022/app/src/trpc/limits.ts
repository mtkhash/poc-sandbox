// 1回のバッチで呼べる手続きの数。サーバー（api/trpc/[trpc]/route.ts の maxBatchSize）とブラウザのリンク（react.tsx の maxItems）で同じ数を使う。
// tRPC の既定は「上限なし」で、post.create を200個まとめた 13.8KB の1回で bcrypt が 18秒 Node を占め、その間の GET / が 16.9秒待たされた
export const MAX_BATCH = 10;
