# day30 の使い捨ての public リポジトリの中身

`mtkhash/day30-security-lab`（public。確かめた後に消す）に置いたもの。コードはわざと危ない書き方をしている。

- `main.go`・`web/seal.ts`: CodeQL と Semgrep が見つけるかを比べる6つの書き方
- `workflows/`: そのリポジトリの `.github/workflows/` に置いた CodeQL と attestations のワークフロー
- `fake-tokens.py`: push protection を試した偽のトークン（形だけ。どこにも発行されていない）を作る
