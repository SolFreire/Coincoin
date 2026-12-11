#!/usr/bin/env bash
# Experimento 8c: quedas (crash-recovery) sob carga, no Docker.
#   um   — n3 cai (SIGKILL) aos 10 s e volta aos 35 s.
#   dois — n3 cai aos 10 s, n4 aos 20 s; n3 volta aos 35 s e n4 aos 45 s.
# Os nós voltam com os próprios volumes: recuperam a cadeia do disco e sincronizam o resto.
#
# Uso (da raiz do repositório): experiments/quedas.sh
# Variáveis: CENARIOS="um dois"  REPETICOES=3  WORKERS=4
set -euo pipefail
source "$(dirname "$0")/lib.sh"

plan() {
	case "$1" in
	um) printf '10 kill n3\n35 start n3\n' ;;
	dois) printf '10 kill n3\n20 kill n4\n35 start n3\n45 start n4\n' ;;
	*) echo "cenário desconhecido: $1" >&2; return 1 ;;
	esac
}

apply() { compose "$1" "$2" >/dev/null 2>&1; }

run_batch quedas "${CENARIOS:-um dois}" "${REPETICOES:-3}" "${WORKERS:-4}" 60s
