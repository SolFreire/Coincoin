# Experimento: um-r2

- Início: 2026-12-10T16:43:22-03:00 (unix ms 1796931802514; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2535 | 2535 | 0 | 0 | 0 | 42.25 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 47ms | 112ms | 3.117s |

## Vivacidade

- Blocos durante o experimento: 639
- Maior tempo sem bloco novo durante a carga: 3.25s (a partir de 12.751s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 640 alturas, 1920 comparações |
| Sem duplicação | ok | 2539 transações distintas |
| Confirmadas estão na cadeia | ok | 2535 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
