# Experimento: lento-r1

- Início: 2026-12-11T07:48:03-03:00 (unix ms 1796986083722; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1876 | 1876 | 0 | 0 | 0 | 31.27 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 67ms | 111ms | 3.309s |

## Vivacidade

- Blocos durante o experimento: 488
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 16.501s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 489 alturas, 1467 comparações |
| Sem duplicação | ok | 1880 transações distintas |
| Confirmadas estão na cadeia | ok | 1876 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
