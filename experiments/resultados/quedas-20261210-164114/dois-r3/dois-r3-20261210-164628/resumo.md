# Experimento: dois-r3

- Início: 2026-12-10T16:46:28-03:00 (unix ms 1796931988383; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1349 | 1349 | 0 | 0 | 0 | 22.48 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 70ms | 113ms | 20.75s |

## Vivacidade

- Blocos durante o experimento: 343
- Maior tempo sem bloco novo durante a carga: 20.749s (a partir de 20.251s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 344 alturas, 1032 comparações |
| Sem duplicação | ok | 1353 transações distintas |
| Confirmadas estão na cadeia | ok | 1349 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
