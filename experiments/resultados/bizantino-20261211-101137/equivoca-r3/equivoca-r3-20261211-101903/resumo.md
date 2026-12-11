# Experimento: equivoca-r3

- Início: 2026-12-11T10:19:03-03:00 (unix ms 1796995143189; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1803 | 1803 | 0 | 0 | 0 | 30.05 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 73ms | 107ms | 2.168s |

## Vivacidade

- Blocos durante o experimento: 451
- Maior tempo sem bloco novo durante a carga: 2.251s (a partir de 6.75s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 453 alturas, 1359 comparações |
| Sem duplicação | ok | 1807 transações distintas |
| Confirmadas estão na cadeia | ok | 1803 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
