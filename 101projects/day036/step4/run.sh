#!/bin/bash
# ステップ4の実験。products/sns で db が起動していること。捨て用の DB（sns_step4）を作り直して流し、終わりに消す
cd "$(dirname "$0")" || exit 1
C="docker compose -f ../../products/sns/compose.yaml exec -T db psql -U app -X -q -v ON_ERROR_STOP=1"
$C -d postgres -c 'DROP DATABASE IF EXISTS sns_step4' -c 'CREATE DATABASE sns_step4' || exit 1
$C -d sns_step4 < schema.sql || exit 1
go run . "$@"
rc=$?
$C -d postgres -c 'DROP DATABASE sns_step4' -c 'DROP ROLE exp_account' -c 'DROP ROLE exp_social'
exit $rc
