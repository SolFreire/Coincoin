# Experimento: atraso-r1

- Início: 2026-12-11T07:44:57-03:00 (unix ms 1796985897147; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1517 | 1517 | 0 | 0 | 0 | 25.28 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 89ms | 772ms | 887ms |

## Vivacidade

- Blocos durante o experimento: 427
- Maior tempo sem bloco novo durante a carga: 501ms (a partir de 34.75s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 430 alturas, 1290 comparações |
| Sem duplicação | ok | 1521 transações distintas |
| Confirmadas estão na cadeia | ok | 1517 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
