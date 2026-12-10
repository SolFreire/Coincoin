# Experimento: um-r1

- Início: 2026-12-10T16:41:18-03:00 (unix ms 1796931678299; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2031 | 2031 | 0 | 0 | 0 | 33.85 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 74ms | 114ms | 3.129s |

## Vivacidade

- Blocos durante o experimento: 533
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 26.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 534 alturas, 1602 comparações |
| Sem duplicação | ok | 2035 transações distintas |
| Confirmadas estão na cadeia | ok | 2031 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
