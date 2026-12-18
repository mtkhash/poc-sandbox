# day64 ステップ4: ステップ2の二重の構成に、BFF のセッションを Cookie に、世代の覚えを足す。 . ./env4.sh
S4="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
. "$S4/../env2.sh"
export COMPOSE_FILE="$S4/../../../products/sns/compose.yaml:$S4/compose.pgss.yaml"
export BFF_SESSION_STORE=cookie
export TOKEN_GEN_TTL=${TOKEN_GEN_TTL:-5s}
export TOKEN_GEN_STALE=${TOKEN_GEN_STALE:-5m}
