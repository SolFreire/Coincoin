# Experimento: w2-r3

- Início: 2026-12-10T16:28:16-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 2 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 960 | 960 | 0 | 0 | 0 | 32.00 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 66ms | 110ms | 154ms |

## Vivacidade

- Blocos durante o experimento: 487
- Maior tempo sem bloco novo durante a carga: 251ms (a partir de 12s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 488 alturas, 1464 comparações |
| Sem duplicação | ok | 962 transações distintas |
| Confirmadas estão na cadeia | ok | 960 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
