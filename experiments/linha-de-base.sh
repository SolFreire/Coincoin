#!/usr/bin/env bash
# Experimento 8b: linha de base. Rede saudável no Docker, carga crescente.
# Cada rodada começa de uma rede nova (docker compose down -v APAGA os volumes nX-data).
#
# Uso (da raiz do repositório): experiments/linha-de-base.sh
# Variáveis: WORKERS="1 2 4 8 16"  REPETICOES=3  DURACAO=30s  POLL=20ms
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
workers="${WORKERS:-1 2 4 8 16}"
reps="${REPETICOES:-3}"
duration="${DURACAO:-30s}"
poll="${POLL:-20ms}"
out="$root/experiments/resultados/linha-de-base-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$out"

compose() { docker compose -f "$root/deploy/docker-compose.yml" "$@"; }
nodes="http://127.0.0.1:8081,http://127.0.0.1:8082,http://127.0.0.1:8083,http://127.0.0.1:8084"

wait_healthy() {
	for _ in $(seq 1 60); do
		local ok=0
		for port in 8081 8082 8083 8084; do
			curl -fs "http://127.0.0.1:$port/health" | grep -q '"status":"ok"' && ok=$((ok + 1))
		done
		[[ $ok -eq 4 ]] && return 0
		sleep 1
	done
	echo "a rede não ficou saudável em 60 s" >&2
	return 1
}

exp="$out/coincoin-exp"
(cd "$root/node" && go build -o "$exp" ./cmd/coincoin-exp)
compose build --quiet

trap 'compose down -v --remove-orphans >/dev/null 2>&1 || true' EXIT
for rep in $(seq 1 "$reps"); do
	for w in $workers; do
		label="w$w-r$rep"
		echo "=== $label: rede nova, $w workers por $duration"
		compose down -v --remove-orphans >/dev/null 2>&1
		compose up -d >/dev/null 2>&1
		wait_healthy
		"$exp" -nodes "$nodes" -label "$label" -workers "$w" -duration "$duration" -drain 20s \
			-poll "$poll" -out "$out" -summary "$out/rodadas.csv" | grep -E '^\| [0-9]' || true
	done
done
rm -f "$exp"
echo "resultados em $out"
