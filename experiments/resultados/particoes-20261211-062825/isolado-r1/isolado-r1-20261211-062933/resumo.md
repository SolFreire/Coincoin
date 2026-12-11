# Experimento: isolado-r1

- Início: 2026-12-11T06:29:33-03:00 (unix ms 1796981373390; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2366 | 2366 | 0 | 0 | 0 | 39.43 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 65ms | 108ms | 23.019s |

## Vivacidade

- Blocos durante o experimento: 611
- Maior tempo sem bloco novo durante a carga: 3.25s (a partir de 27.501s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 612 alturas, 1836 comparações |
| Sem duplicação | ok | 2370 transações distintas |
| Confirmadas estão na cadeia | ok | 2366 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
