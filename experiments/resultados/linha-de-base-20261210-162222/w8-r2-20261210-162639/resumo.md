# Experimento: w8-r2

- Início: 2026-12-10T16:26:39-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 8 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 3551 | 3551 | 0 | 0 | 0 | 118.36 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 69ms | 115ms | 218ms |

## Vivacidade

- Blocos durante o experimento: 462
- Maior tempo sem bloco novo durante a carga: 253ms (a partir de 8.25s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 467 alturas, 1401 comparações |
| Sem duplicação | ok | 3559 transações distintas |
| Confirmadas estão na cadeia | ok | 3551 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
