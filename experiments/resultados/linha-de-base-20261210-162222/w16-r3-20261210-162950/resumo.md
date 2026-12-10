# Experimento: w16-r3

- Início: 2026-12-10T16:29:50-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 16 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 5597 | 5597 | 0 | 0 | 0 | 186.57 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 91ms | 119ms | 300ms |

## Vivacidade

- Blocos durante o experimento: 376
- Maior tempo sem bloco novo durante a carga: 251ms (a partir de 23.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 380 alturas, 1140 comparações |
| Sem duplicação | ok | 5613 transações distintas |
| Confirmadas estão na cadeia | ok | 5597 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
