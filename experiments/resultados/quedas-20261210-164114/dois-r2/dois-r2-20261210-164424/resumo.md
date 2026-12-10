# Experimento: dois-r2

- Início: 2026-12-10T16:44:24-03:00 (unix ms 1796931864980; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1303 | 1303 | 0 | 0 | 0 | 21.72 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 88ms | 116ms | 26.88s |

## Vivacidade

- Blocos durante o experimento: 333
- Maior tempo sem bloco novo durante a carga: 26.749s (a partir de 19.251s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 334 alturas, 1002 comparações |
| Sem duplicação | ok | 1307 transações distintas |
| Confirmadas estão na cadeia | ok | 1303 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
