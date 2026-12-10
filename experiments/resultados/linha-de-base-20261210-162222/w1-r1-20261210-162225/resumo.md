# Experimento: w1-r1

- Início: 2026-12-10T16:22:25-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 1 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 396 | 396 | 0 | 0 | 0 | 13.20 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 86ms | 108ms | 112ms |

## Vivacidade

- Blocos durante o experimento: 396
- Maior tempo sem bloco novo durante a carga: 251ms (a partir de 0s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 397 alturas, 1191 comparações |
| Sem duplicação | ok | 397 transações distintas |
| Confirmadas estão na cadeia | ok | 396 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
