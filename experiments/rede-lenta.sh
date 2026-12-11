#!/usr/bin/env bash
# Experimento 8e: rede lenta e com perda sob carga, no Docker (tc netem só no tráfego entre nós).
#   atraso  — todos os nós: 100 ms ± 20 ms por sentido, dos 10 s aos 40 s (rede de longa distância).
#   perda   — todos os nós: 10% dos pacotes descartados, dos 10 s aos 40 s.
#   extremo — todos os nós: 2500 ms por sentido, maior que o TimeoutPropose (2 s).
#   lento   — só o n4: 2500 ms por sentido; os outros três formam quórum sem ele.
# O netem age na saída (egress) de cada nó e só para os IPs dos outros nós: o cliente (no host)
# continua com a rede normal, então a latência medida é a do consenso, não a do cliente.
#
# Uso (da raiz do repositório): experiments/rede-lenta.sh
# Variáveis: CENARIOS="atraso perda extremo lento"  REPETICOES=3  WORKERS=4
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

plan() {
	case "$1" in
	atraso) printf '10 slow n1,n2,n3,n4 delay 100ms 20ms distribution normal\n40 clear\n' ;;
	perda) printf '10 slow n1,n2,n3,n4 loss 10%%\n40 clear\n' ;;
	extremo) printf '10 slow n1,n2,n3,n4 delay 2500ms\n40 clear\n' ;;
	lento) printf '10 slow n4 delay 2500ms\n40 clear\n' ;;
	*) echo "cenário desconhecido: $1" >&2; return 1 ;;
	esac
}

ip_of() { compose exec -T "$1" hostname -i | awk '{print $1}'; }
as_root() { compose exec -T -u root "$@"; }

# slow <nós> <parâmetros do netem...>: em cada nó da lista, uma fila prio com uma quarta faixa
# que passa pelo netem; filtros u32 mandam para ela só o que vai para os outros nós.
slow() {
	local targets="$1" node peer cmds var
	shift
	for node in n1 n2 n3 n4; do printf -v "ip_$node" '%s' "$(ip_of "$node")"; done
	for node in ${targets//,/ }; do
		cmds="tc qdisc add dev eth0 root handle 1: prio bands 4 && tc qdisc add dev eth0 parent 1:4 handle 40: netem $*"
		for peer in n1 n2 n3 n4; do
			[[ $peer == "$node" ]] && continue
			var="ip_$peer"
			cmds+=" && tc filter add dev eth0 parent 1: protocol ip u32 match ip dst ${!var}/32 flowid 1:4"
		done
		as_root "$node" sh -c "$cmds"
	done
}

clear_all() {
	local node
	for node in n1 n2 n3 n4; do as_root "$node" sh -c 'tc qdisc del dev eth0 root 2>/dev/null || true'; done
}

apply() {
	case "$1" in
	slow) shift; slow "$@" ;;
	clear) clear_all ;;
	esac
}

[[ ${BASH_SOURCE[0]} == "$0" ]] || return 0
run_batch rede-lenta "${CENARIOS:-atraso perda extremo lento}" "${REPETICOES:-3}" "${WORKERS:-4}" 60s
