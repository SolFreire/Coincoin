# Experimento: lento-r4

- Início: 2026-12-11T09:49:55-03:00 (unix ms 1796993395899; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1298 | 1298 | 0 | 0 | 0 | 21.63 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 107ms | 112ms | 3.407s |

## Vivacidade

- Blocos durante o experimento: 331
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 30s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 333 alturas, 999 comparações |
| Sem duplicação | ok | 1302 transações distintas |
| Confirmadas estão na cadeia | ok | 1298 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
