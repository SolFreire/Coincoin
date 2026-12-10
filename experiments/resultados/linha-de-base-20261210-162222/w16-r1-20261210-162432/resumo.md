# Experimento: w16-r1

- Início: 2026-12-10T16:24:32-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 16 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 4974 | 4974 | 0 | 0 | 0 | 165.80 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 96ms | 122ms | 188ms |

## Vivacidade

- Blocos durante o experimento: 340
- Maior tempo sem bloco novo durante a carga: 252ms (a partir de 4.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 344 alturas, 1032 comparações |
| Sem duplicação | ok | 4990 transações distintas |
| Confirmadas estão na cadeia | ok | 4974 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
