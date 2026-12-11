# Experimento: extremo-r3

- Início: 2026-12-11T07:55:16-03:00 (unix ms 1796986516169; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1754 | 1754 | 0 | 0 | 0 | 29.23 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 83ms | 108ms | 25.494s |

## Vivacidade

- Blocos durante o experimento: 451
- Maior tempo sem bloco novo durante a carga: 25.25s (a partir de 10.001s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 452 alturas, 1356 comparações |
| Sem duplicação | ok | 1758 transações distintas |
| Confirmadas estão na cadeia | ok | 1754 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
