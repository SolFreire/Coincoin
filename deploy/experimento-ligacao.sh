#!/usr/bin/env bash
# Experimento: corta só a ligação n1↔n2 e mostra a transação chegando a n2 por outro caminho.
#
# Uso (de dentro de deploy/, com a rede no ar: docker compose up -d --build):
#   ./experimento-ligacao.sh
set -euo pipefail
cd "$(dirname "$0")"

compose() { docker compose "$@"; }
logs_since() { compose logs --no-log-prefix --since "$1" "$2" 2>/dev/null | sed -E 's/time=[^ ]+ //'; }

ip_of() { compose exec -T "$1" hostname -i | awk '{print $1}'; }
cut_link() { compose exec -T -u root n1 iptables "$1" INPUT -s "$2" -j DROP
             compose exec -T -u root n1 iptables "$1" OUTPUT -d "$2" -j DROP; }

n2_ip="$(ip_of n2)"
start="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "1. cortando a ligação n1↔n2 (n2 = $n2_ip); n1 continua falando com n3 e n4"
cut_link -A "$n2_ip"
trap 'cut_link -D "$n2_ip" 2>/dev/null || true' EXIT

echo "2. esperando o detector de falhas de n1 desistir de n2 (até ~8 s)"
for _ in $(seq 1 20); do
	logs_since "$start" n1 | grep -q 'msg="par desconectado" .*par=n2' && break
	sleep 0.5
done
logs_since "$start" n1 | grep -E 'par=n2' | grep -E 'suspeito|desconectado'

echo "3. enviando uma transação para n1"
(cd ../node && go run ./cmd/coincoin-tx -node http://127.0.0.1:8081 -amount 10)
echo
sleep 2

echo "4. quem entregou a transação a cada nó"
for node in n2 n3 n4; do
	logs_since "$start" "$node" | grep 'msg="transação aceita"' || echo "$node: não recebeu"
done

echo "5. religando n1↔n2"
cut_link -D "$n2_ip"
trap - EXIT
sleep 2
logs_since "$start" n1 | grep -E 'msg="par conectado" .*par=n2' | tail -1
