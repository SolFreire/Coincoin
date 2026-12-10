# Experimento: w8-r3

- Início: 2026-12-10T16:29:19-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 8 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2766 | 2766 | 0 | 0 | 0 | 92.20 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 91ms | 115ms | 145ms |

## Vivacidade

- Blocos durante o experimento: 365
- Maior tempo sem bloco novo durante a carga: 251ms (a partir de 3.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 368 alturas, 1104 comparações |
| Sem duplicação | ok | 2774 transações distintas |
| Confirmadas estão na cadeia | ok | 2766 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
