# Coincoin

Blockchain permissionada com consenso tolerante a falhas bizantinas e smart contracts,
desenvolvida como projeto da disciplina de Sistemas Distribuídos (IFCE).

## Partes

| Pasta | Conteúdo | Estado |
|---|---|---|
| `app/` | Cliente iOS em Swift/UIKit (carteira e cliente leve) | Fala com os 4 nós via `NodePool` (`COINCOIN_NODES`, ADR 0021) ou com o mock |
| `node/` | Nó validador em Go | Malha, gossip, consenso bizantino (Tendermint, n = 4, f = 1), API completa e persistência |
| `api/` | Contrato HTTP entre app e nó: a fonte da verdade | Rascunho |
| `deploy/` | Docker Compose da rede de nós | 4 nós em contêineres e experimento de ligação cortada |
| `experiments/` | Scripts e resultados dos experimentos de falha | Linha de base, quedas, partições e rede lenta medidas (8b–8e); falta o bizantino sob carga e o relatório |
| `testvectors/` | Chave, payload e assinatura de referência (gerados pelo app) | Gerados; falta o nó conferir |
| `docs/` | Relatório e registro de decisões | Em andamento |

## Fases

0. Ambiente e repositório
1. App com mock
2. Vetores de teste de assinatura
3. Fundamentos do nó: sockets, framing, heartbeat
4. Rede em Docker com gossip
5. Cadeia e API HTTP real
6. Integração app ↔ nó
7. Consenso bizantino
8. Experimentos de falha
9. Smart contracts
10. Demonstração na LAN e relatório

## Rodar a rede local

Requer Go (versão em `node/go.mod`). De dentro de `node/`:

```bash
go test -race ./...        # testes
scripts/rede-local.sh      # sobe 4 nós no loopback; Ctrl+C encerra
```

Em outro terminal, para ver o detector de falhas agir:

```bash
pkill -9 -f 'coincoin-node -id n3'      # n3 cai: os outros percebem na hora
pkill -STOP -f 'coincoin-node -id n2'   # n2 congela: suspeito em ~3 s, derrubado em ~6 s
pkill -CONT -f 'coincoin-node -id n2'   # n2 volta e é reconectado
```

Com um validador bizantino (fase 7): os três honestos continuam decidindo os mesmos blocos.

```bash
BIZANTINO=n4=equivocate scripts/rede-local.sh   # n4 diz coisas diferentes a pares diferentes
BIZANTINO=n4=silent scripts/rede-local.sh       # n4 não vota
```

Para enviar uma transação de teste (com a rede no ar):

```bash
go run ./cmd/coincoin-tx -node http://127.0.0.1:8081 -amount 10
```

## Rodar a rede no Docker

Requer Docker (OrbStack, Docker Desktop ou Colima). De dentro de `deploy/`:

```bash
docker compose up -d --build   # 4 nós; API de cada um em 127.0.0.1:8081–8084
./experimento-ligacao.sh       # corta n1↔n2 e mostra a transação chegando a n2 por outro nó
docker compose down            # encerra
```
