#!/usr/bin/env bash
# Experimento 8f: validadores bizantinos sob carga, no Docker. O comportamento é escolhido na
# subida (-byzantine) e vale a rodada inteira; as marcas aos 10 s e 40 s só alinham a janela
# do janela.py com a dos outros experimentos.
#   calado    — n4 silent: acompanha a cadeia mas nunca propõe nem vota.
#   equivoca  — n4 equivocate: duas propostas por rodada e votos contraditórios (f = 1).
#   dois      — n3 e n4 equivocate: f + 1 = 2 bizantinos, além do que o protocolo tolera.
#
# Uso (da raiz do repositório): experiments/bizantino.sh
# Variáveis: CENARIOS="calado equivoca dois"  REPETICOES=3  WORKERS=4
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

prepare() {
	export BIZANTINO_N1="" BIZANTINO_N2="" BIZANTINO_N3="" BIZANTINO_N4=""
	case "$1" in
	calado) BIZANTINO_N4=silent ;;
	equivoca) BIZANTINO_N4=equivocate ;;
	dois) BIZANTINO_N3=equivocate BIZANTINO_N4=equivocate ;;
	*) echo "cenário desconhecido: $1" >&2; return 1 ;;
	esac
}

plan() { printf '10 mark inicio\n40 mark fim\n'; }

apply() { :; }

[[ ${BASH_SOURCE[0]} == "$0" ]] || return 0
run_batch bizantino "${CENARIOS:-calado equivoca dois}" "${REPETICOES:-3}" "${WORKERS:-4}" 60s
