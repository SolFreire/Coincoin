# Experimento: extremo-r2

- Início: 2026-12-11T07:51:07-03:00 (unix ms 1796986267807; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1672 | 1672 | 0 | 0 | 0 | 27.87 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 69ms | 113ms | 26.249s |

## Vivacidade

- Blocos durante o experimento: 436
- Maior tempo sem bloco novo durante a carga: 26.25s (a partir de 10.751s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 438 alturas, 1314 comparações |
| Sem duplicação | ok | 1676 transações distintas |
| Confirmadas estão na cadeia | ok | 1672 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
