# day37: SNS の MCP サーバー

SNS の外向けの API（`/v2`、API キー。day27）を、MCP サーバーとして包み、Claude から使えるようにする。参考: [microsoft/mcp-for-beginners](https://github.com/microsoft/mcp-for-beginners)（第3章 サーバー・クライアント・stdio・HTTP・Inspector・ホスト、第2章 セキュリティ）。

## 進め方

1=準備（SDK・仕様の版を確かめ、`/v2` から出す道具を決める）、2=stdio のサーバー（`products/sns/mcp/`、Inspector で確かめる）、3=Claude Code から使う（ホスト側の設定）、4=自作のクライアント（SDK で接続し、道具の一覧・呼び出し。Claude API につなぐ）、5=HTTP のサーバー（リモート、API キーの Bearer）、6=プロンプトインジェクション（投稿の本文に仕込んだ指示に従うか。止め方を比べる）、7=まとめ。

## ステップ1: 準備

- **仕様の版**: 現行は `2026-07-28`（2026-07-28 公開）。`initialize` の握手と `Mcp-Session-Id` が消え、リクエストごとに版・クライアントの情報を `_meta` に載せる（ステートレス）。Streamable HTTP では `Mcp-Method`・`Mcp-Name` のヘッダーが要る。教材（mcp-for-beginners）の第3章の例は `2025-11-25` のものが残るので、差は手元で動かして見る
- **SDK**: Go は公式 `modelcontextprotocol/go-sdk` v1.8.0（2026-09-14。`2026-07-28` まで交渉する。Go 1.27.1 で `go mod tidy` と build が通ることを確かめた）。TS は `@modelcontextprotocol/client`・`server` 2.4.0（2026-10-23）
- **`/v2` は15の操作**。道具に出すのは読み取り6つ: `getMe`・`getProfile`・`listUserPosts`・`getPost`・`getTimeline`・`listFollowRequests`。書き込み9つ（投稿・消す・いいね・フォロー・承認・プロフィール変更）はステップ6まで出さない。**`search_posts` は `/v2` にない**（day28 の検索は Go の内側の道具）ので、道具にしない
- **サーバーは `/v2` を HTTP で呼ぶだけ**（DB・core に触らない）。API キー（read）は環境変数で渡す。道具の入力は Go の型から JSON Schema が作られる（`jsonschema` タグ）ので、OpenAPI の説明をどこまで写すかがステップ2の論点
- 道具の注釈 `ToolAnnotations.ReadOnlyHint` を読み取りの道具に付ける。ただし SDK の文書にもあるとおり**ヒントでしかなく**、信用しない相手の注釈で判断してはいけない（ステップ6）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| | |
