# day4: QRコード生成API（Docker / Linuxコンテナ基礎）

テキストやURLを渡すとQRコード画像を返す小さなAPI。初めてDocker/Linuxコンテナに触れ、Dockerfile作成・イメージビルド・コンテナ実行の基礎を掴むのが目的。

## ステータス

計画中（実装はこれから）

## 構成

```
ブラウザ → Node.js（Express）API → QR生成ライブラリ → QRコード画像を返す
```

上記をDockerコンテナ上で動かし、ホストにNode.jsをインストールしなくても`docker run`だけで動作する状態を作る。

- **見える成果**: フォームにテキストを入力して送信すると、QRコード画像が表示される。`docker build`→`docker run`でローカルのコンテナから起動できることを確認する

## スコープ外（今回はやらないこと）

- 認証・永続化（DBは使わない。まずはコンテナ化そのものに集中する）
- クラウドへのデプロイ（day7のFargateで扱う予定）

## 今後の発展（day5以降の予定）

このQRアプリを土台に、day5以降で同じアプリを育てていく計画。

- **day5（Go言語）**: このアプリをGoで書き直し、マルチステージビルドで再コンテナ化。Node.js版とのイメージサイズの違いを比較する
- **day6（GitHub Actions）**: Go版に対してCI（lint/test/build、コンテナレジストリへのpush）を構築
- **day7（Fargate）**: day6でビルドしたイメージをECS Fargateにデプロイ
- **day8（Terraform）**: day7のFargate環境をコード化し、`terraform apply`で再現できるようにする

## 前提

- Docker Desktop（またはOrbStack等の代替ランタイム）のインストール
