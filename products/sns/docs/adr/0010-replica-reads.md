# ADR-0010 social の読み取りを replica に逃がせるようにする

状態: 採用（day58）。既定の方式（`READ_AFTER_WRITE`）は未決

## 背景

day58 で replica を足すと、書いた直後の読み直しが replica に行き、200 回中 199 回が 500 になった。

## 決定

social の読み取りを replica へ送れるようにする（compose の profile で付けた時だけ）。書いた直後の読み直しは primary で読む。replica の読み取りは 200ms で切り、超えたら primary で読み直す。

## 捨てた案

- `remote_apply`（replica に反映するまで待つ）: POST に 103ms 乗る
- LSN を覚えて追いつくまで待つ: sticky より得なのは、書いた後に間が空く人だけ

## 結果

- 払うもの: 落ちうる部品が増える。sticky と LSN の覚えは Go のメモリだけにあり、Go が複数台だと効かない。同じマシンでは速くならない
- 未決: 既定は空（いつも replica）で、どの方式を既定にするかを決めていない

## 追記

- day64: primary が落ちると、replica で読む時も鍵とプロフィールを primary から引くので、読み取りも止まる（改善案に記録。コードは変えていない）
