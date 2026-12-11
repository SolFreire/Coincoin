# Experimento: lento-r3

- Início: 2026-12-11T07:56:18-03:00 (unix ms 1796986578620; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2164 | 2164 | 0 | 0 | 0 | 36.07 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 92ms | 113ms | 3.381s |

## Vivacidade

- Blocos durante o experimento: 556
- Maior tempo sem bloco novo durante a carga: 3.25s (a partir de 14.252s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 557 alturas, 1671 comparações |
| Sem duplicação | ok | 2168 transações distintas |
| Confirmadas estão na cadeia | ok | 2164 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
