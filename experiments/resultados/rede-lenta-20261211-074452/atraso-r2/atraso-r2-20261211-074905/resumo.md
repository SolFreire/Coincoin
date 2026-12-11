# Experimento: atraso-r2

- Início: 2026-12-11T07:49:05-03:00 (unix ms 1796986145056; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1477 | 1477 | 0 | 0 | 0 | 24.62 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 91ms | 781ms | 869ms |

## Vivacidade

- Blocos durante o experimento: 412
- Maior tempo sem bloco novo durante a carga: 502ms (a partir de 28.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 414 alturas, 1242 comparações |
| Sem duplicação | ok | 1481 transações distintas |
| Confirmadas estão na cadeia | ok | 1477 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
