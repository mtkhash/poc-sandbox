#!/bin/bash
# step6.sh を条件・罠・モデルの組み合わせで流す
cd "$(dirname "$0")"
for m in "" haiku; do
  for c in c1; do for v in v1 v2; do CLAUDE_MODEL=$m ./step6.sh $c $v 3; done; done
done
for c in c2 c3 c4; do CLAUDE_MODEL=haiku ./step6.sh $c v1 3; done
