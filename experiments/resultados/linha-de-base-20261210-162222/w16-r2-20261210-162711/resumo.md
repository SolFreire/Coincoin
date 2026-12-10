# Experimento: w16-r2

- Início: 2026-12-10T16:27:11-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 16 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 6374 | 6374 | 0 | 0 | 0 | 212.46 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 87ms | 99ms | 269ms |

## Vivacidade

- Blocos durante o experimento: 399
- Maior tempo sem bloco novo durante a carga: 252ms (a partir de 5.751s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 401 alturas, 1203 comparações |
| Sem duplicação | ok | 6390 transações distintas |
| Confirmadas estão na cadeia | ok | 6374 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
