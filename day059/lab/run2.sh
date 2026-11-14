#!/bin/bash
# day59 ステップ2: 全部の条件を2回ずつ流す
cd "$(dirname "$0")"
for i in 1 2; do
  LAB_SHUTDOWN=kill bash step2.sh A-$i lb
  LAB_SHUTDOWN=plain API_STOP_GRACE=10s bash step2.sh B-$i lb
  bash step2.sh C-$i lb
  SHUTDOWN_DRAIN=5s bash step2.sh D-$i lb
  bash step2.sh S-$i single
done
