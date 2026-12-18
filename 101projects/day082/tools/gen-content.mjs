// 記事 12 本を作る（A・B で同じ中身を使う）
import { writeFileSync } from 'node:fs';
const topics = [
  ['first-post', 'はじめての記事', 'このメディアを始めた理由と、これから書くこと'],
  ['coffee-beans', 'コーヒー豆の選び方', '焙煎の深さと産地で味がどう変わるか'],
  ['hand-drip', 'ハンドドリップの基本', '湯の温度と注ぐ速さを変えて味を比べた'],
  ['grinder', 'ミルの比較', '手挽きと電動で粒のそろい方を見た'],
  ['water', '水で味は変わるか', '硬度の違う水で同じ豆を淹れた'],
  ['cold-brew', '水出しの作り方', '時間と濃さの関係'],
  ['latte-art', 'ラテアートの練習', 'ミルクの泡の細かさと形の出やすさ'],
  ['cafe-tokyo', '東京の喫茶店めぐり', '昔からある店の一杯'],
  ['decaf', 'カフェインレスの豆', '抜き方の違いと味'],
  ['storage', '豆の保存', '常温・冷蔵・冷凍で 4 週間おいた'],
  ['espresso', 'エスプレッソの抽出', '圧と時間とクレマ'],
  ['summary', '1 年のまとめ', 'よく読まれた記事と書き方の変化'],
];
topics.forEach(([slug, title, desc], i) => {
  const next = topics[(i + 1) % topics.length];
  const date = `2026-${String(i + 1).padStart(2, '0')}-10`;
  writeFileSync(`content/posts/${slug}.md`, `---
title: ${title}
description: ${desc}。手元で試した結果をまとめる。
date: ${date}
---

本文の目印 ${slug}-body。${desc}について書く。

${'ここに本文が続く。'.repeat(20)}

次は[${next[1]}](/posts/${next[0]}/)を読んでください。
`);
});
