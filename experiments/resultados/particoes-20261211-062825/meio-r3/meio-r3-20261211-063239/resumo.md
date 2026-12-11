# Experimento: meio-r3

- Início: 2026-12-11T06:32:39-03:00 (unix ms 1796981559795; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2024 | 2024 | 0 | 0 | 0 | 33.73 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 88ms | 93ms | 22.199s |

## Vivacidade

- Blocos durante o experimento: 506
- Maior tempo sem bloco novo durante a carga: 22.25s (a partir de 10.75s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 507 alturas, 1521 comparações |
| Sem duplicação | ok | 2028 transações distintas |
| Confirmadas estão na cadeia | ok | 2024 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
