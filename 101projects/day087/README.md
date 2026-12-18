# day87 デスクトップアプリと PWA（SNS を PWA・Tauri・Electron で配る）

SNS（`products/sns/`）を PWA にし、同じ SNS を Tauri 2 と Electron の shell（SNS の URL をウィンドウに開くだけのアプリ）で包んで、大きさ・メモリ・裏側を呼ぶ境界・署名と更新・入れ方を比べる。PWA は SNS に残し、shell は使い捨ての実験として `day087/` に置く。

ステップ: 1=SNS を PWA に、2=shell を作り大きさとビルドの時間、3=起動とメモリ、4=ログインと裏側を呼ぶ境界、5=署名・Gatekeeper・更新、6=入れ方と消した後に残るもの

## まとめ

```
大きさ   : .app は Electron 257MB・Tauri 6.1MB（42 倍）。PWA は SNS に 9KB 足すだけ
メモリ   : footprint は 111MB と 88MB（WebKit の 3 プロセスを足す）。重いのはページを描くエンジンで、shell ではない
起動     : 慣らしの後は 0.4 秒で同じ。初回は 3.4 秒と 1.7 秒（Electron は 250MB の Framework を読む）
境界     : preload・capability が絞るのはオリジンまで。同じオリジンに紛れた JS を止めたのは SNS の CSP
配る     : ad-hoc の .app は、ダウンロード（quarantine）すると両方とも開けない。brew の cask も quarantine を付ける
更新     : PWA は開き直して 2 秒。Electron は Developer ID がないと入らない。Tauri は自前の鍵があれば入る
```

| | PWA | Tauri | Electron |
|---|---|---|---|
| 配る物 | 9KB（SW・圏外の頁・アイコン） | .app 6.1MB・.dmg 2.3MB | .app 257MB・.dmg 119MB |
| 初回のビルド | なし | 114 秒（crate 216 個）、手元に約 1.5GB | 60 秒 |
| メモリ（footprint） | +13MB（動いている Chrome に窓を足す）／186MB（Chrome から立てる） | 88MB | 111MB |
| 手元のファイル | 選ぶ画面（利用者の操作が要る）か OPFS だけ | command で何でも（ACL でオリジンを絞る） | preload で何でも |
| ダウンロードした人が開く | URL を開くだけ | Developer ID と公証が要る | 同左 |
| 改ざん | — | 実行ファイルの 1 バイトでカーネルが止める | `app.asar` の JS は書き換えても動く（fuse が既定で無効） |
| 自動更新 | SW の入れ替え（開き直した時） | updater の鍵（OS の署名とは別） | Squirrel.Mac は Developer ID が前提 |
| 消した後に残る | ブラウザの中 | 3 か所 71 ファイル・1.9MB | 111 ファイル・8MB |

ブラウザの中でできることで足りるなら PWA にする。手元のファイル・ホットキー・常駐が要る時だけ shell にし、その時は Developer ID・公証・更新の鍵と、CSP の重さを払う。Tauri と Electron の差は配る物の大きさと初回の起動で大きく、メモリでは小さい。

## ステータス

完了

```sh
cd products/sns && docker compose --profile web up -d --build    # PWA になった SNS（:8100）
cd day087 && npm install
node step1.mjs > step1-fix.txt      # 圏外・リンク・ログアウトの後・Cookie だけ消えた後（Chromium、edge を止めて圏外にする）
node step1-install.mjs              # Chrome のインストールの判定（CDP）
brew install rustup && rustup default stable   # Tauri に要る Rust（keg-only なので PATH に /opt/homebrew/opt/rustup/bin を足す）
sh step2.sh > step2.txt             # Tauri と Electron の shell を作り、ビルドの時間と大きさ
sh step3.sh                         # 起動の速さとメモリ（5 回）、PWA は空のプロファイルの Chrome（step3.txt）
sh step4.sh                         # ログイン・preload・capability・PWA の口（step4.txt）
sh step5.sh                         # Gatekeeper・改ざん・PWA の SW の入れ替え・自動更新（step5.txt）
sh step6.sh                         # 自作の tap の cask・使った後に残るもの・pkg（step6.txt）
```

版: Tauri 2.13.1（wry 0.58.2・tauri-plugin-updater 2.14.1）、Rust 1.100.1、Electron 45.7.0、electron-builder 26.18.0、Chrome 158、Homebrew 7.0.21、macOS 27.2（M1・8GB）。証明書（Developer ID）はなく、どちらの shell も ad-hoc 署名。

## ステップ1: SNS を PWA に

足したのは [manifest.ts](https://github.com/mtkhash/poc-sandbox/blob/day87/products/sns/web/src/app/manifest.ts)・[sw.js](https://github.com/mtkhash/poc-sandbox/blob/day87/products/sns/web/public/sw.js)・[offline.html](https://github.com/mtkhash/poc-sandbox/blob/day87/products/sns/web/public/offline.html)・アイコン 2 つ・[sw-register.tsx](https://github.com/mtkhash/poc-sandbox/blob/day87/products/sns/web/src/components/sw-register.tsx)（計 9,087 バイト + manifest 269 バイト）。Docker のイメージに `public/` を写すよう Dockerfile も直した。Chrome のインストールの判定（`Page.getInstallabilityErrors`）は 0 件。

SW は、ページを開く要求（navigate）をネット → 写し → 圏外の頁の順に返し、`/_next/static/` は写しを先に返す。圏外は edge を止めて作った（[step1-fix.txt](step1-fix.txt)）。

| 場面 | 見えたもの |
|---|---|
| 登録・投稿の直後 | `/` の写しはまだない（ログインの後の移動は Server Action の RSC で、navigate ではない） |
| `/` を開き直してから圏外で開く | 最後のタイムライン（写しの HTML と JS 11 件） |
| 圏外でリンクを押す | 圏外の頁（RSC の fetch が失敗し、Next.js が `Falling back to browser navigation` でふつうの遷移に切り替える） |
| ログアウトの後、圏外で `/`（直す前） | 前の人のタイムライン |
| 直した後: ログアウトの後／Cookie だけ消えた後 | 圏外の頁 |

ログアウトも Server Action なので `/` の写しは上書きされず、つながった時の `/` もログインへの 307（navigate では status 0 の `opaqueredirect`）なので写さない。そのため前の人の写しが残った。ログアウトのボタンで SW に `postMessage` して消し、ボタンを通らない時（期限切れ・別の端末）は、`/` がログインへの 307 になったら SW が消すようにした。期限が切れたまま一度もつながらずに圏外で開くと、まだ残る。

## ステップ2: shell を作り、大きさとビルドの時間

[tauri/](tauri/)（`frontendDist` に `http://localhost:8100`）と [electron/](electron/)（`loadURL`、contextIsolation・sandbox）。どちらも ad-hoc 署名・hardened runtime（[step2.txt](step2.txt)）。

| | Electron | Tauri |
|---|---|---|
| .app | 263,420 KB（Electron Framework 256,088 KB） | 6,236 KB（実行ファイル 6,324,224 バイト・アイコン・Info.plist だけ） |
| .dmg | 119.3MB | 2.3MB |
| 初回のビルド | 60.0 秒（npm install 5.0 + electron-builder 54.9） | 113.5 秒（crate の取得 7.3 + コンパイル 106.2） |
| 2 回目 | 25.9 秒 | 23.0 秒 |
| 作る側の手元 | Electron の本体の写し 2 つ（115MB・118MB） | `~/.cargo` 683MB・`target` 792MB |

Electron の 97% は Chromium と Node.js（Framework）で、shell の中身が十数行でも減らない。Tauri は WebKit を OS から借りるので入らない。代わりに Tauri は、初回に 216 個の crate をコンパイルする。Electron はコンパイルせず、時間の多くは本体の取得と dmg への圧縮。

## ステップ3: 起動とメモリ

ログインしていない `/login` で、5 回の真ん中（[step3.txt](step3.txt)）。Tauri は、親が launchd の WebKit のプロセスを起動の前後の差で足した。PWA は空のプロファイルの Chrome の `--app=`。

| | プロセス | footprint | RSS | 起動（慣らしの後） | 起動（初回） |
|---|---|---|---|---|---|
| Electron | 4 | 111MB | 404MB | 416ms | 3,379ms |
| Tauri（WebKit 3 つを含む） | 4 | 88MB | 201MB | 449ms | 1,715ms |
| PWA: 動いている Chrome に窓を足す | +1 | +13MB（Chrome 全体 +42MB） | +64MB | 228ms | 246ms |
| PWA: Chrome から立てる | 7 | 186MB | 691MB | 553ms | 1,199ms |

| プロセス（1 回目） | footprint |
|---|---|
| Electron: main・GPU・utility・Renderer | 41・29・8・35MB |
| Tauri: 本体・WebKit の GPU・WebContent・Networking | 29・11・41・8MB |

いちばん重いのは、どちらもページを描くプロセス（Renderer 35MB・WebContent 41MB）で、同じページなら同じくらい使う。RSS が半分になるのは、Electron の各 Helper が 250MB の Framework をそれぞれ数え、Tauri の WebKit は OS の共有キャッシュにあるため。初回の起動の差も、Framework をディスクから読むかどうか。PWA が軽いのは、開いている Chrome に相乗りする時だけ。

## ステップ4: ログインと、裏側を呼ぶ境界

shell に「メモを Application Support に 1 ファイル書く」裏側を足した（Electron は preload の `contextBridge` → `ipcMain.handle`、Tauri は `#[tauri::command] save_note`）。XSS の代わりに、ページに後から JS を入れた（[step4.txt](step4.txt)）。

| | 結果 |
|---|---|
| ログイン | Electron・Tauri とも `/` へ。WKWebView も http の localhost で `Secure` の `sid` を受け取った（day59 の Safari とは違う）。Cookie は `~/Library/HTTPStorages/<ID>.binarycookies` |
| Electron: ページの `require`・`process` | `undefined`（`window.sns` だけ出る） |
| Electron: 後から入れた JS → `saveNote` | 書けた。main で送り手のオリジンを確かめても、同じオリジンなので通る。127.0.0.1 からは拒否 |
| Tauri: capability に remote なし | `frontendDist` のオリジンから書けた。127.0.0.1 からは `Command save_note not allowed by ACL` |
| Tauri: remote に `http://localhost:8100/*` | 同じ（`frontendDist` は初めから local 扱い） |
| Tauri: 拒否されるオリジンの `window.__TAURI__` | 出ている（止めるのは invoke の時の ACL） |
| インラインの `<script>` の差し込み | 両方とも動かない（SNS の CSP の nonce） |
| PWA: `showSaveFilePicker` | 操作なしでは `Must be handling a user gesture to show a file picker.`。書けるのは選ぶ画面と OPFS |

preload・ACL が見るのはオリジンまでで、同じオリジンに紛れた JS は通す。shell は XSS を「サイトの中」から「手元のファイル」へ広げるので、CSP が要になる。PWA は黙って書く手段がないので、そこまで広がらない。

## ステップ5: 署名・Gatekeeper・更新

ダウンロードの代わりに `xattr -w com.apple.quarantine` を付けた（[step5.txt](step5.txt)）。

| 試し | `spctl --assess` | 起動 |
|---|---|---|
| quarantine なし（両方） | rejected | した |
| quarantine あり（両方） | rejected | しない（App Translocation で検査、`Code did not match any currently allowed policy`） |
| Tauri の署名を外す | no usable signature | しない（`Launchd job spawn failed`） |
| Electron の `app.asar` の JS を同じ長さで書き換え | `a sealed resource is missing or invalid` | した。書き換えた JS が動いた |
| Tauri の実行ファイルの 1 バイト | invalid signature | しない（kernel `CODE SIGNING: … rejecting invalid page`・SIGKILL） |

Gatekeeper が検査するのは、quarantine の付いた物を初めて開く時だけ。ad-hoc には Developer ID も公証もないので、ダウンロードした人は開けない。カーネルが照らすのは実行ファイルのページだけで、`app.asar` はただのデータ（Electron の fuse `EnableEmbeddedAsarIntegrityValidation` は既定で無効）。

| 更新 | 結果 |
|---|---|
| PWA（SW を v2 → v3） | 開いたまま 30 秒では何も起きない。開き直すと 2,002ms で新しい SW が受け持ち、3,034ms で写しの箱が v3 だけに |
| Electron（Squirrel.Mac） | 116MB の zip を落とした後 `did not pass validation: コードは指定されたコード要件を満たしていません` |
| Tauri（updater の鍵が合う） | 0.1.0 → 0.2.0 が 148ms で入った |
| Tauri（別の鍵） | `The signature was created with a different key than the one provided` |

Squirrel.Mac は新しい版が今の版と同じ Developer ID の要件を満たすかを見る。Tauri の updater は OS の署名とは別の鍵（minisign）で見るので、ad-hoc でも入る。その鍵をなくすと、配った全員に更新を届けられない。

## ステップ6: 入れ方と、消した後に残るもの

[step6.txt](step6.txt)。

| | 結果 |
|---|---|
| 自作の tap の cask（[step6-sns-tauri.rb](step6-sns-tauri.rb)）で入れた Tauri | `com.apple.quarantine` が付き、起動しない。`--no-quarantine` は `Error: invalid option` |
| Electron を使って .app を消す | `Application Support/SNS Electron` に 111 ファイル・8,008 KB（GPU のキャッシュ 5,704 KB・Service Worker・Cookies など） |
| Tauri を使って `brew uninstall --cask` | `WebKit/<ID>` 38 ファイル・`Caches/<ID>` 32 ファイル・`HTTPStorages` の Cookie（計 1,896 KB）がそのまま |
| `brew uninstall --cask --zap` | `zap` 欄に書いた場所をゴミ箱へ移した（~/Library から 0 か所） |
| `pkgbuild` の .pkg（署名なし）を `installer -target CurrentUserHomeDirectory` | 管理者なしで `~/Applications` に入った（quarantine なし）。受領は `~/Library/Receipts` |
| `pkgutil --forget` | 受領だけ消え、.app は残る |
| rustup（formula） | keg-only。`/opt/homebrew/bin` には `rustup` のリンクだけで、cargo は keg の中の bash から `libexec` を呼ぶ |

ホームに書くのはアプリで、brew・pkg は知らない。消すには cask の `zap` に場所を書いておくしかない。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| PWA で圏外の時に何が見えるか | 開き直した `/` は最後のタイムライン。写しのないページは圏外の頁。写しは開いた時にしかできない |
| ログアウトの後に前の人のものが見えるか | 見えた。ボタンとログインへの 307 で写しを消すようにした |
| shell の大きさとビルドの時間 | 42 倍（257MB と 6.1MB）。初回のビルドは Electron が 1.9 倍速い |
| メモリと起動の速さ | footprint は 2 割差。起動は初回だけ Tauri が 2 倍速い |
| PWA は軽いか | 開いている Chrome に足すと 13MB・228ms。Chrome から立てると最も重い |
| shell の中でログインできるか | 両方できた |
| 外から読んだページに裏側を呼ばせる境界 | Tauri は `frontendDist` 以外のオリジンを ACL で拒否。Electron は送り手を自分で確かめる。同じオリジンの XSS はどちらも通し、止めたのは CSP |
| 署名なしで配れるか | ダウンロード（quarantine）すると開けない。brew の cask でも同じ |
| 改ざん | Electron の JS は通り、Tauri の実行ファイルは止まる |
| 自動更新 | PWA は開き直しで 2 秒、Tauri は鍵で入り、Electron は Developer ID がないと入らない |
| 消した後に残るもの | どちらもホームに残る。`--zap` だけが消す（ゴミ箱へ） |

## 後片付け

写した .app・updater の秘密鍵・`target`（1.2GB）・`electron/dist`・Electron の本体のキャッシュ（243MB）・tap・入れた .app と受領・shell の保存データを消した。`--zap` が移した Tauri の保存データはゴミ箱にある。Rust（rustup・`~/.rustup`・`~/.cargo`）は残す。消す時は `brew uninstall rustup` と `~/.rustup`・`~/.cargo` を消す。SNS の利用者 `d87*` は手元の DB に残る。
