#!/usr/bin/env bash
# Sobe uma rede de N nós (padrão 4) no loopback, cada um num processo.
# Os logs dos nós saem juntos neste terminal. Ctrl+C encerra todos.
#
# Uso: scripts/rede-local.sh [quantidade]      (rodar de dentro de node/)
#
# Para provocar falhas, em outro terminal:
#   pkill -9 -f 'coincoin-node -id n3'     mata o n3 (o par fecha a conexão)
#   pkill -STOP -f 'coincoin-node -id n2'  congela o n2 (vivo, mas calado)
#   pkill -CONT -f 'coincoin-node -id n2'  descongela o n2
#
# Cada nó grava a cadeia em data/<id>/ e a refaz ao subir de novo.
# Para recomeçar do gênese, apague essa pasta com a rede parada.
#
# Para enviar uma transação (de dentro de node/):
#   go run ./cmd/coincoin-tx -node http://127.0.0.1:8081 -amount 10
#
# Para pôr um validador bizantino na rede (fase 7):
#   BIZANTINO=n4=equivocate scripts/rede-local.sh    (ou n4=silent)
set -euo pipefail

count="${1:-4}"
base_port=7000
cd "$(dirname "$0")/.."

go build -o bin/coincoin-node ./cmd/coincoin-node

peers_except() {
	local self="$1" list=""
	for ((i = 1; i <= count; i++)); do
		[[ $i -eq $self ]] && continue
		list+="n$i@127.0.0.1:$((base_port + i)),"
	done
	echo "${list%,}"
}

BIZANTINO="${BIZANTINO:-}"
byzantine_id="${BIZANTINO%%=*}"
byzantine_mode="${BIZANTINO#*=}"

pids=()
trap 'kill -INT "${pids[@]}" 2>/dev/null; wait' INT TERM EXIT

for ((i = 1; i <= count; i++)); do
	extra=()
	[[ -n "${BIZANTINO:-}" && "n$i" == "$byzantine_id" ]] && extra=(-byzantine "$byzantine_mode")
	bin/coincoin-node -id "n$i" -listen "127.0.0.1:$((base_port + i))" -api "127.0.0.1:$((8080 + i))" \
		-peers "$(peers_except "$i")" ${extra[@]+"${extra[@]}"} &
	pids+=($!)
done

echo "rede com $count nós no ar (p2p $((base_port + 1))–$((base_port + count)), API $((8081))–$((8080 + count))). Ctrl+C para encerrar."
wait
