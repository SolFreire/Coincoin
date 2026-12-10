#!/usr/bin/env bash
# Experimento 8c: quedas (crash-recovery) sob carga, no Docker.
#   um   — n3 cai (SIGKILL) aos 10 s e volta aos 35 s.
#   dois — n3 cai aos 10 s, n4 aos 20 s; n3 volta aos 35 s e n4 aos 45 s.
# Cada rodada começa de uma rede nova (docker compose down -v APAGA os volumes nX-data).
# Os nós voltam com os próprios volumes: recuperam a cadeia do disco e sincronizam o resto.
#
# Uso (da raiz do repositório): experiments/quedas.sh
# Variáveis: CENARIOS="um dois"  REPETICOES=3  WORKERS=4
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
scenarios="${CENARIOS:-um dois}"
reps="${REPETICOES:-3}"
workers="${WORKERS:-4}"
out="$root/experiments/resultados/quedas-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$out"

compose() { docker compose -f "$root/deploy/docker-compose.yml" "$@"; }
nodes="http://127.0.0.1:8081,http://127.0.0.1:8082,http://127.0.0.1:8083,http://127.0.0.1:8084"
now_ms() { python3 -c 'import time; print(int(time.time()*1000))'; }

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

# plan <cenário>: linhas "segundo ação nó", em ordem
plan() {
	case "$1" in
	um) printf '10 kill n3\n35 start n3\n' ;;
	dois) printf '10 kill n3\n20 kill n4\n35 start n3\n45 start n4\n' ;;
	*) echo "cenário desconhecido: $1" >&2; return 1 ;;
	esac
}

# inject: aplica o plano contando a partir de $launched e grava "unix_ms,ação,nó"
inject() {
	while read -r at action node; do
		local target=$((launched + at * 1000))
		while (($(now_ms) < target)); do sleep 0.05; done
		compose "$action" "$node" >/dev/null 2>&1
		echo "$(now_ms),$action,$node"
	done < <(plan "$scenario")
}

exp="$out/coincoin-exp"
(cd "$root/node" && go build -o "$exp" ./cmd/coincoin-exp)
compose build --quiet

trap 'compose down -v --remove-orphans >/dev/null 2>&1 || true' EXIT
for rep in $(seq 1 "$reps"); do
	for scenario in $scenarios; do
		label="$scenario-r$rep"
		run_dir="$out/$label"
		mkdir -p "$run_dir"
		echo "=== $label: rede nova, $workers workers por 60 s"
		compose down -v --remove-orphans >/dev/null 2>&1
		compose up -d >/dev/null 2>&1
		wait_healthy

		"$exp" -nodes "$nodes" -label "$label" -workers "$workers" -duration 60s -drain 40s \
			-poll 20ms -out "$run_dir" -summary "$out/rodadas.csv" > "$run_dir/saida.txt" &
		pid=$!
		launched="$(now_ms)"
		inject > "$run_dir/eventos-abs.csv"
		wait "$pid" || echo "  coincoin-exp saiu com $? (1 = invariante violado)"
		compose logs --no-color --timestamps 2>&1 | gzip -9 > "$run_dir/nos.log.gz"
		# converte para ms desde o início da carga, a mesma régua dos CSVs
		start="$(sed -n 's/.*unix ms \([0-9]*\).*/\1/p' "$run_dir"/*/resumo.md | head -1)"
		{ echo "t_ms,acao,no"; awk -F, -v s="$start" '{print $1-s","$2","$3}' "$run_dir/eventos-abs.csv"; } > "$run_dir/eventos.csv"
		rm -f "$run_dir/eventos-abs.csv"
		grep -E '^\| (Acordo|Sem dup|Confirmadas|Conserv)' "$run_dir/saida.txt" | cut -d'|' -f2,3
	done
done
rm -f "$exp"
echo "resultados em $out"
