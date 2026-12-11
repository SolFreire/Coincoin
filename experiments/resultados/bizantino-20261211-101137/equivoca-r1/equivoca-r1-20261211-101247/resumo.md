# Experimento: equivoca-r1

- Início: 2026-12-11T10:12:47-03:00 (unix ms 1796994767554; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2130 | 2130 | 0 | 0 | 0 | 35.50 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 47ms | 101ms | 2.053s |

## Vivacidade

- Blocos durante o experimento: 542
- Maior tempo sem bloco novo durante a carga: 2.25s (a partir de 31.501s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 543 alturas, 1629 comparações |
| Sem duplicação | ok | 2134 transações distintas |
| Confirmadas estão na cadeia | ok | 2130 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
