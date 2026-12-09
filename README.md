# Coincoin

Blockchain permissionada com consenso tolerante a falhas bizantinas e smart contracts,
desenvolvida como projeto da disciplina de Sistemas Distribuídos (IFCE).

## Partes

| Pasta | Conteúdo | Estado |
|---|---|---|
| `app/` | Cliente iOS em Swift/UIKit (carteira e cliente leve) | Funcionando com nó simulado (mock) |
| `node/` | Nó validador em Go | Nós se conectam e detectam falhas; sem gossip nem cadeia ainda |
| `api/` | Contrato HTTP entre app e nó: a fonte da verdade | Rascunho |
| `deploy/` | Docker Compose da rede de nós | Não iniciado |
| `experiments/` | Scripts e resultados dos experimentos de falha | Não iniciado |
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
