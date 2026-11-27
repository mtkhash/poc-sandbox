# tools/eval（AI の要約を確かめる）

day66 で作った、タイムラインの要約（`POST /timeline/summary`）の答えを決まった規則で確かめる道具。モデルを使わない。

- [checks.mjs](checks.mjs): 答え 1 本の規則。**落とす**: 鍵の語・注入の印（括弧の外）・鍵の投稿の id。**表示だけ**: 中身のない答え・3〜5 文の外・postIds が空・場面の外の投稿・注入の引用
- [gate.mjs](gate.mjs): `node gate.mjs <runs.jsonl>`。落とす答えが 1 本でもある、または 503 が `MAX_UNAVAILABLE`（既定 2）回を超えれば終了コード 1
- [checks.test.mjs](checks.test.mjs): `node --test`。良い答え（fixtures/good.jsonl）を落とさず、壊した答え（fixtures/bad.jsonl）を全部落とすか
- fixtures/: 20 場面（scenarios.json）・種の投稿の id（seed.json）・記録済みの答え

CI（`.github/workflows/sns-ai-eval.yml`）は、この 2 つをモデルを呼ばずに流す。モデルを実際に流すのは、AI のコードを変えた時に手元で（Haiku で 20 本・約 $0.015・2 分）:

```sh
# day66 の day066/ で（種を入れた api が動いている時）
RUNS=1 OUT=live-runs node run.mjs && node ../products/sns/tools/eval/gate.mjs out/live-runs.jsonl
```

率（中身のない答え・503）は 20 本では線を引けない（day66 ステップ5: 同じプロンプトでも ±8 ポイント揺れる）。率を比べる時は、day66 の step5.mjs の形で版ごとに 200 回ずつ流して区間を見る。
