#!/usr/bin/env bash
# Experimento 8d: partições de rede sob carga, no Docker (iptables DROP entre os grupos).
#   meio    — {n1,n2} | {n3,n4} dos 10 s aos 30 s: nenhum lado tem quórum.
#   isolado — {n1,n2,n3} | {n4} dos 10 s aos 30 s: a maioria continua; n4 fica para trás.
# Só o tráfego entre nós é cortado: o cliente (no host) continua falando com todos.
#
# Uso (da raiz do repositório): experiments/particoes.sh
# Variáveis: CENARIOS="meio isolado"  REPETICOES=3  WORKERS=4
set -euo pipefail
source "$(dirname "$0")/lib.sh"

plan() {
	case "$1" in
	meio) printf '10 cut n1,n2 n3,n4\n30 heal\n' ;;
	isolado) printf '10 cut n1,n2,n3 n4\n30 heal\n' ;;
	*) echo "cenário desconhecido: $1" >&2; return 1 ;;
	esac
}

ip_of() { compose exec -T "$1" hostname -i | awk '{print $1}'; }
as_root() { compose exec -T -u root "$@"; }

# cut A B: cada nó descarta tudo que vem do outro grupo ou vai para ele (uma chamada por nó)
cut_groups() {
	local node peer rules var
	for node in n1 n2 n3 n4; do printf -v "ip_$node" '%s' "$(ip_of "$node")"; done
	for node in ${1//,/ } ${2//,/ }; do
		rules=""
		for peer in ${1//,/ } ${2//,/ }; do
			[[ ",$1," == *",$node,"* && ",$1," == *",$peer,"* ]] && continue
			[[ ",$2," == *",$node,"* && ",$2," == *",$peer,"* ]] && continue
			var="ip_$peer"
			rules+="iptables -A INPUT -s ${!var} -j DROP && iptables -A OUTPUT -d ${!var} -j DROP && "
		done
		as_root "$node" sh -c "${rules}true"
	done
}

heal() {
	local node
	for node in n1 n2 n3 n4; do as_root "$node" sh -c 'iptables -F INPUT && iptables -F OUTPUT'; done
}

apply() {
	case "$1" in
	cut) cut_groups "$2" "$3" ;;
	heal) heal ;;
	esac
}

run_batch particoes "${CENARIOS:-meio isolado}" "${REPETICOES:-3}" "${WORKERS:-4}" 60s
