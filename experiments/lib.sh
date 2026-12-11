# Funções comuns dos experimentos de falha (8c em diante). Use com "source".
#
# O script que inclui este arquivo define:
#   plan <cenário>   imprime linhas "<segundo> <ação> <argumentos>", em ordem
#   apply <ação> <argumentos...>   aplica uma linha do plano (sem stdin: "docker compose exec"
#                                  leria o resto do plano)
# e, se quiser, prepare <cenário> (roda antes de subir a rede de cada rodada; ex.: exportar
# BIZANTINO_N4, que o docker-compose.yml passa ao -byzantine)
# e chama: run_batch <nome> "<cenários>" <repetições> <workers> <duração>
#
# PRIMEIRA=<n> numera as repetições a partir de n (para repor uma rodada sem repetir o rótulo).
# Cada rodada começa de uma rede nova (docker compose down -v APAGA os volumes nX-data).

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
nodes="http://127.0.0.1:8081,http://127.0.0.1:8082,http://127.0.0.1:8083,http://127.0.0.1:8084"

compose() { docker compose -f "$root/deploy/docker-compose.yml" "$@"; }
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

# inject <cenário>: aplica o plano contando a partir de $launched; grava
# "unix_ms do início,ação,args,quanto a ação levou em ms,quanto começou atrasada em ms"
inject() {
	local at action args target
	while read -r at action args; do
		target=$((launched + at * 1000))
		while (($(now_ms) < target)); do sleep 0.05; done
		local began; began="$(now_ms)"
		apply "$action" $args < /dev/null
		args="${args//,/+}"
		echo "$began,$action,${args// //},$(($(now_ms) - began)),$((began - target))"
	done < <(plan "$1")
}

run_batch() {
	local name="$1" scenarios="$2" reps="$3" workers="$4" duration="$5"
	local out="$root/experiments/resultados/$name-$(date +%Y%m%d-%H%M%S)"
	mkdir -p "$out"
	local exp="$out/coincoin-exp"
	(cd "$root/node" && go build -o "$exp" ./cmd/coincoin-exp)
	compose build --quiet
	trap 'compose down -v --remove-orphans >/dev/null 2>&1 || true' EXIT
	# com a tela apagada o macOS desacelera o laço do inject (visto no 8e): mantém o Mac acordado
	command -v caffeinate >/dev/null && caffeinate -di -w $$ &

	local rep scenario label run_dir pid start first="${PRIMEIRA:-1}"
	for rep in $(seq "$first" $((first + reps - 1))); do
		for scenario in $scenarios; do
			label="$scenario-r$rep"
			run_dir="$out/$label"
			mkdir -p "$run_dir"
			echo "=== $label: rede nova, $workers workers por $duration"
			compose down -v --remove-orphans >/dev/null 2>&1
			if declare -F prepare >/dev/null; then prepare "$scenario"; fi
			compose up -d >/dev/null 2>&1
			wait_healthy

			"$exp" -nodes "$nodes" -label "$label" -workers "$workers" -duration "$duration" -drain 40s \
				-poll 20ms -out "$run_dir" -summary "$out/rodadas.csv" > "$run_dir/saida.txt" &
			pid=$!
			launched="$(now_ms)"
			inject "$scenario" > "$run_dir/eventos-abs.csv"
			wait "$pid" || echo "  coincoin-exp saiu com $? (1 = invariante violado)"
			compose logs --no-color --timestamps 2>&1 | gzip -9 > "$run_dir/nos.log.gz"
			# converte para ms desde o início da carga, a mesma régua dos CSVs
			start="$(sed -n 's/.*unix ms \([0-9]*\).*/\1/p' "$run_dir"/*/resumo.md | head -1)"
			{ echo "t_ms,acao,alvo,levou_ms,atrasou_ms"; awk -F, -v s="$start" '{print $1-s","$2","$3","$4","$5}' "$run_dir/eventos-abs.csv"; } > "$run_dir/eventos.csv"
			rm -f "$run_dir/eventos-abs.csv"
			grep -E '^\| (Acordo|Sem dup|Confirmadas|Conserv)' "$run_dir/saida.txt" | cut -d'|' -f2,3
		done
	done
	rm -f "$exp"
	echo "resultados em $out"
}
