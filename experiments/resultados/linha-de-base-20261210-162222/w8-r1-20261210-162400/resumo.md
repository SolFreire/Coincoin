# Experimento: w8-r1

- Início: 2026-12-10T16:24:00-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 8 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 3164 | 3164 | 0 | 0 | 0 | 105.47 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 86ms | 91ms | 449ms |

## Vivacidade

- Blocos durante o experimento: 397
- Maior tempo sem bloco novo durante a carga: 499ms (a partir de 7.502s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 399 alturas, 1197 comparações |
| Sem duplicação | ok | 3172 transações distintas |
| Confirmadas estão na cadeia | ok | 3164 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
