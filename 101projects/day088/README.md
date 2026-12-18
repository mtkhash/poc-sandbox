# day88 スマホアプリ（SNS のクライアントを SwiftUI と React Native で作る）

SNS（`products/sns/`）の `/v2` を呼ぶ iOS のアプリを、SwiftUI と React Native（Expo）で同じ機能（ログイン・タイムライン・投稿・下書き・通知）に作り、大きさ・ログインとトークンの置き場所・起動とメモリ・状態の復元・更新の届き方・通知と署名を比べる。アプリは使い捨ての実験として `day088/` に置き、SNS には戻り先のスキームと `no-store` を足した。動かしたのはシミュレーターだけ（実機・Apple Developer Program なし）。

ステップ: 1=雛形と大きさ、2=ログインとトークンの置き場所、3=タイムライン・起動・メモリ、4=裏で終わらされた時と圏外、5=改ざんと OTA、6=通知と署名に要るもの

## まとめ

```
大きさ   : .app は SwiftUI 3.1MB・RN 29MB。SwiftUI の 3.1MB はほぼ OpenAPI の生成とランタイム（外すと 72KB）
ログイン : どちらもシステムのブラウザ＋PKCE。Safari の Cookie を共有するので、2 つ目のアプリはパスワードなし
置き場所 : 平文で見つかったのは AsyncStorage と、Cache-Control のない応答の Cache.db（Bearer 付き）
起動     : 1 件目までは 2.24 秒で同じ（シミュレーターの固定の分が大きい）。RN の上乗せは最初の画面の 0.16 秒
メモリ   : 500 件をスクロールした後 45MB と 101MB。JS の中にもデータと木を持つ分、件数とともに開く
状態     : 裏に回った後に落ちれば両方戻る。@SceneStorage は裏に回った時だけ書くので、前にいる時の落ちでは消えた
更新     : RN は JS だけ審査なしで次の起動から（OTA）。その JS は署名で守られず、書き換えても動いた
通知     : どちらも OS の同じ仕組み。device token に aps-environment、実機と APNs には Developer Program が要る
```

| | SwiftUI | React Native（Expo） |
|---|---|---|
| .app（Release） | 3,160KB | 29,680KB（React 12MB・Hermes 6MB・Expo の部品 8MB） |
| 初回のビルド | SPM 6 秒 ＋ 83 秒（生成の道具のコンパイル） | npm 4 秒 ＋ pod install 103 秒（Pod 262 個）＋ 73 秒 |
| 型の生成 | 7,109 行の Swift（動く時のコード） | 831 行の `.d.ts`（ビルドで消える） |
| トークン | Keychain | AsyncStorage（平文のファイル）か expo-secure-store（Keychain） |
| 起動から 1 件目 | 2,242ms | 2,240ms |
| footprint（500 件の後） | 44.8MB | 101.1MB |
| 状態の復元 | `@SceneStorage`（OS が裏に回った時に書く） | 自分で書く（打つたびに書ける） |
| 更新 | 毎回ビルドと審査 | JS は OTA で次の起動から。ネイティブを変えたら審査 |
| .app の改ざん | 実行ファイルはカーネルが止める | `main.jsbundle` は書き換えても動く |
| 通知 | UNUserNotificationCenter | expo-notifications（`aps-environment` を自動で足す） |

位置づけのために、測っていない 2 つも並べる。

| | Capacitor（WebView） | Flutter |
|---|---|---|
| 画面 | WKWebView の中の HTML（day87 の Tauri と同じ形） | 自前の描画エンジン |
| 向く時 | Web がすでにあり、ストアと通知だけが欲しい | 2 つの OS で見た目をそろえたい |
| 払うもの | 手触り、審査 4.2（Web を包んだだけは断られる） | Dart、描画エンジンの同梱 |

iOS だけで OS の機能を深く使うなら SwiftUI。Web のチームで iOS と Android を出すなら RN にし、トークンの置き場所・メモリ・JS が署名で守られないことを払う。Web で足りるなら PWA（day87）のまま。

## ステータス

完了

```sh
cd products/sns && docker compose --profile web up -d --build
brew install xcodegen cocoapods openjdk maestro
# Xcode は xcode-select を替えず、各コマンドの前に DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer を付ける
cd day088 && sh step1.sh > step1.txt 2>&1       # 雛形・型の生成・Release のビルド時間と大きさ
sh step2.sh > step2.txt 2>&1; sh step2-storage.sh; node step2-refuse.mjs   # ログイン（Maestro）・置き場所・断られる例
node step3-seed.mjs && sh step3.sh > step3.txt 2>&1   # 500 件の種・起動・メモリ・投稿（受け口 step3-collect.py を :9988 で）
sh step4.sh > step4.txt 2>&1                    # 終わり方ごとの復元・圏外・ログアウト
sh step5-tamper.sh; sh step5-ota.sh             # 改ざん・OTA（updates-server/server.mjs を :8188 で）
sh step6.sh swift|rn; sh step6-deny.sh swift|rn; sh step6-sign.sh   # 通知・拒否・署名
```

版: Xcode 27.2、Swift 6.4.2、iOS 27.2 のシミュレーター（iPhone 17）、XcodeGen 2.49.1、swift-openapi-generator 1.14.4、Expo 58.1.3、React Native 0.88.2、Hermes（バイトコード 99）、expo-updates 58.0.23、CocoaPods 1.17.0、openapi-typescript 7.13.0、macOS 27.2（M1・8GB）。

## ステップ1: 雛形と大きさ

SwiftUI は XcodeGen の [project.yml](swift/project.yml) と swift-openapi-generator（SPM のビルドプラグイン）、RN は `create-expo-app` と openapi-typescript ＋ openapi-fetch。どちらも `/v2` の仕様から型を作り、Release・シミュレーター向けにビルドした（[step1.txt](step1.txt)）。

| | SwiftUI | SwiftUI（生成なし） | RN |
|---|---|---|---|
| .app | 3,160KB | 72KB | 29,680KB |
| 初回の xcodebuild | 83.1 秒 | 8 秒 | 72.9 秒（別に pod install 102.6 秒） |
| 2 回目 | 7.4 秒 | — | 15.4 秒 |
| 手元に取られた容量 | 約 0.6GB | — | 約 3.1GB（CocoaPods のキャッシュ 1.2GB） |

SwiftUI・Foundation は OS にあるので .app に入らない。Swift の 3.1MB と 83 秒は、生成した 7,109 行（型を struct とデコードの処理として機械語にする）と、生成の道具（Mac 向けの OpenAPIKit など）のコンパイル。TS の型はビルドで消え、残るのは小さい openapi-fetch だけ。RN の 2 回目が長いのは、毎回 Metro でまとめ直して Hermes のバイトコードにするため。

生成の道具を iOS 向けにビルドさせないよう、`-sdk iphonesimulator` ではなく `-destination 'generic/platform=iOS Simulator'` にした。`create-expo-app` は `AGENTS.md`・`LICENSE`・`.claude/settings.json` も置くので消した。

## ステップ2: ログインとトークンの置き場所

アプリは初回に DCR で client を作り、ASWebAuthenticationSession（RN は expo-web-browser）で SNS の `/oauth/authorize` を開き、PKCE のコードを `/v2` 宛てのトークンに換える（RFC 8252）。SNS には 2 つ足した（[step2.txt](step2.txt)・[step2-refuse.txt](step2-refuse.txt)）。

- application_type が native の client に、逆ドメインの形の private-use スキーム（`dev.example.snsswift:/callback`）を許す（[oauth.go](https://github.com/mtkhash/poc-sandbox/blob/day88/products/sns/api/internal/account/internal/core/oauth/oauth.go) の `privateUseScheme`）。ドットのないスキーム・`javascript:` は 400 `invalid_redirect_uri`
- `OAUTH_RESOURCES` に `/v2` を足し、交換を通さずに aud=/v2 のトークンを出す。MCP サーバー宛てのトークンで `/v2` を呼ぶと 401

| 順 | SNS のパスワードの欄 |
|---|---|
| 1. SwiftUI（Safari に Cookie なし） | 出た |
| 2. RN（1 の後） | 出ない（確認と同意だけ） |
| 3. SwiftUI を ephemeral で | 出た（「サインインに使います」の確認は出ない） |

ASWebAuthenticationSession は Safari と Cookie を共有し、1 つ目のログインの `sid` が残るので、2 つ目はログイン済みになる。確認の画面は、この共有の確認。iOS 27.2 のシミュレーターは、http の localhost でも `Secure` の Cookie を受け取った。iPhone の Safari が名前の先頭を大文字にしてログインに失敗したので、名前の欄に `autoCapitalize="none"` を付けた。

| 置き場所（Mac から見えるシミュレーターのファイル） | 平文で見つかったか |
|---|---|
| RN・AsyncStorage | 見つかった（`Library/Application Support/<bundle id>/RCTAsyncLocalStorage_V1/manifest.json`） |
| RN・expo-secure-store／SwiftUI・Keychain | 見つからない（`keychain-2-debug.db` の data は約 2KB の暗号化された blob） |
| `Library/Caches/<bundle id>/Cache.db-wal` | 両方のアプリで、`Authorization: Bearer` 付きの `/v2/me` の要求と応答の JSON |

`/v2` が `Cache-Control` を返さず、URLSession の既定の URLCache が保存した（RN の fetch も中身は URLSession）。端末の private なキャッシュは Authorization 付きでも保存してよい（RFC 9111 3.5）ので、ステップ3で SNS に `no-store` を足した。Keychain は署名のない .app では -34018 で入らず、ad-hoc 署名で入った。生成した Swift のクライアントは、小数の秒の `createdAt` で `DecodingError` になり、日時の変換を自作した（TS は string のまま受ける）。

## ステップ3: タイムライン・起動・メモリ

一覧（`List`・`FlatList`）・ページ送り・投稿・refresh を足し、500 件の種で測った（[step3.txt](step3.txt)）。起動は `simctl launch` の直前からの 10 回の中央値。

| | SwiftUI | RN |
|---|---|---|
| 最初の画面 | 2,013ms | 2,177ms |
| 1 件目 | 2,242ms | 2,240ms |
| footprint（一覧の直後、50 件） | 25.0MB | 38.6MB |
| footprint（最後までスクロールした後） | 44.8MB | 101.1MB（JS の heap 29.4MB） |
| 投稿 → 先頭に出るまで | 106・224・265ms | 361・184・64ms |

SwiftUI でもプロセスの開始から最初の画面まで 1.8 秒あり、起動の多くはシミュレーターの固定の分。RN の JS の読み込みは、最初の画面の差の 0.16 秒として出た。メモリは、`List` が画面の外の行を使い回すのに対し、RN は JS の中にも 500 件の object と React の木を持つので、件数とともに差が開いた。

RN の最初の版は、一覧と次のページの読み込みが同時に同じ refresh を送り、SNS（day68 の「2 回目が来たら系列ごと止める」）にログアウトされた。両方のアプリで refresh を 1 本だけ飛ばす（single-flight）形にした。SNS の外向けの入口（`/v1`・`/v2`）に `Cache-Control: no-store` を付けた（[main.go](https://github.com/mtkhash/poc-sandbox/blob/day88/products/sns/api/main.go) の `noStore`）後、Cache.db に新しい行は増えなかった。

## ステップ4: 裏で終わらされた時と圏外

下書きと先頭の行を、SwiftUI は `@SceneStorage`、RN は AsyncStorage（打つたびに）に置き、裏に回してから終わらせた（[step4.txt](step4.txt)）。

| 終わり方 | SwiftUI | RN |
|---|---|---|
| 裏に回して `kill -9`（jetsam の代わり）3 回 | 下書き・位置とも戻った | 戻った |
| 裏に回して `simctl terminate` 3 回 | 戻った | 戻った |
| 裏に回して 2 秒で `kill -9` | 戻った | 戻った |
| 前に出したまま、打って 0.1 秒で `kill -9` | 1 つ前の下書きに戻った | 打った下書きが戻った |
| 圏外（api を止めた）で起動 | 写しの 50 件と「圏外: 前回の内容」 | 写しの 50 件 |
| ログアウト | 写し・下書き・位置が消えた | 同左 |

`@SceneStorage` は、裏に回ってから 1.2〜1.8 秒後にだけ `Library/Saved Application State/<bundle id>.savedState/` の plist に書く（文字列は UTF-16 で、grep では見つからない）。OS が終わらせる前には必ず裏に回るので本来の用途では足りるが、前にいる時のクラッシュは守れない。`simctl terminate` は、切り替えの画面ではじく操作と同じ扱いにはならなかった。本物の切り替えの画面は、画面なしのシミュレーターでは開けなかった。裏に回る時の画面の写し（`Library/SplashBoard/Snapshots`）も両方に残る。

## ステップ5: 改ざんと OTA

画面の題を、署名し直さずに同じバイト数で書き換えた（[step5.txt](step5.txt)）。

| | SwiftUI（実行ファイル） | RN（`main.jsbundle`） |
|---|---|---|
| `codesign --verify` | invalid signature | a sealed resource is missing or invalid |
| simctl install | 入った | 入った |
| 起動 | 落ちた（`SIGKILL (Code Signature Invalid)`・`Invalid Page`） | 書き換えた題で動いた |
| 中の文字列 | URL・スキームが読める（15 バイト以下は `mov`・`movk` の即値） | URL・`oauth/token`・`code_verifier` が読める |

シミュレーターのアプリも Mac のプロセスで、カーネルが照らすのは実行するページだけ。Hermes が読むバイトコードは確かめられない（day87 の Tauri と Electron の asar と同じ形）。

expo-updates と自前の更新サーバー（[updates-server/server.mjs](updates-server/server.mjs)、Expo Updates protocol v1）で OTA を試した。

| | 結果 |
|---|---|
| 既定（待たない）で v2 を置く | 1 回目は v1 で起動して裏で取得、2 回目に v2 |
| 5 秒待つ設定で v3 を置く | 1 回目に v3。起動が約 2.5 秒から 4.6 秒に延びた |
| runtimeVersion が違う更新 | 取得したが、使わない |
| 起動の直後に throw する更新 | 2 回目で throw し、直前の v3 ではなく埋め込みの v1 に戻った |
| SwiftUI の題を変える | 再ビルド 15.6 秒 ＋ 入れ直し 3.2 秒（配るにはこの後に審査） |

更新は毎回、差分ではなくバンドル全体（1.65MB）を取りに行った。

## ステップ6: 通知と、署名に要るもの

APNs の代わりに `xcrun simctl push` で payload（[push/like.apns.tmpl](push/like.apns.tmpl)）を入れた（[step6.txt](step6.txt)）。2 つのアプリで同じ結果。

| 場面 | 結果 |
|---|---|
| 裏・止まっている | バナーが出て、押すと payload の投稿まで飛んだ |
| 前 | `willPresent`（RN は `handleNotification`）が呼ばれ、出す・出さないをアプリが決める |
| 許可を拒否した後 | simctl push が `UNErrorDomain 2003 … Source is not authorized` で失敗 |

| 試したこと | 結果 |
|---|---|
| SwiftUI（`aps-environment` なし）の device token | `NSCocoaErrorDomain 3000: no valid "aps-environment" entitlement string found` |
| RN の device token | 取れた（expo-notifications の config plugin が `aps-environment=development` を自動で足していた。外すと同じエラー） |
| SwiftUI に `aps-environment` を足して ad-hoc 署名 | 取れた |
| 拒否した後の device token | 返る（宛先で、出すかどうかの許可とは別） |
| RN の Expo push token | `No "projectId" found`（EAS のプロジェクトが要る） |
| 実機向けのビルド（アカウントなし） | `requires a development team`／ad-hoc では `requires a provisioning profile` |

expo-notifications は、APNs に直に送った payload の一番上のキーを `content.data` に入れず（Expo の通知サービスの形の `body` だけ）、`trigger.payload` から読んだ。シミュレーターの entitlements は署名ではなく実行ファイルの `__TEXT,__entitlements` に入る。

| やりたいこと | 要るもの |
|---|---|
| シミュレーターで動かす・simctl push | なし |
| シミュレーターで device token | `aps-environment`（無料） |
| 自分の実機 | development team（無料の Apple ID は 7 日で切れる。実機がないので確かめていない） |
| 本物の push・TestFlight・App Store | Apple Developer Program |

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 実機に Apple Developer Program が要るか | シミュレーターは不要。実機のビルドは development team がないと止まる（実機での確かめはしていない） |
| OpenAPI からの型の生成 | Swift は 7,109 行で .app の大半と初回のビルドの大半。TS は 831 行で動く時に残らない。Swift だけ小数の秒の日時で落ちた |
| 大きさとビルドの時間 | 3.1MB と 29MB。xcodebuild は RN が速いが、pod install を足すと RN が 2 倍 |
| ログインとトークンの置き場所 | どちらもシステムのブラウザ＋PKCE。平文は AsyncStorage と、no-store のない応答のキャッシュ |
| 起動とメモリ | 起動は同じ。メモリは RN が 2.3 倍 |
| 端末の中の状態 | 裏に回った後の落ちは両方戻る。前にいる時は打つたびに書く RN だけ戻る |
| 更新の届き方 | RN は JS だけ OTA で次の起動から。壊れた更新は埋め込みの版に戻る |
| .app の中身と改ざん | 文字列はどちらも読める。書き換えて動くのは RN の JS |
| プッシュ通知 | simctl push は許可だけ見る。device token には `aps-environment`、本物の APNs には Developer Program |
| ストアへの申請 | Developer Program がないので試していない |

## 後片付け

`day088/build`（4.1GB）・`rn/ios`・`rn/node_modules` を消した。シミュレーターに入れたアプリ・言語の設定（英語）と、CocoaPods・XcodeGen・Maestro・openjdk、CocoaPods のキャッシュ（`~/Library/Caches/CocoaPods` 1.2GB）は残す。SNS の利用者 `mobile88`・`mobilesim` と種の 500 件、DCR の client は手元の DB に残る。
