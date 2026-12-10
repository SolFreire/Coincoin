# Experimento: um-r3

- Início: 2026-12-10T16:45:26-03:00 (unix ms 1796931926519; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2051 | 2051 | 0 | 0 | 0 | 34.18 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 71ms | 114ms | 3.13s |

## Vivacidade

- Blocos durante o experimento: 527
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 13.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 528 alturas, 1584 comparações |
| Sem duplicação | ok | 2055 transações distintas |
| Confirmadas estão na cadeia | ok | 2051 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
