# Experimento: w2-r2

- Início: 2026-12-10T16:25:35-03:00
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 2 workers em laço fechado, 30s de carga + até 20s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 661 | 661 | 0 | 0 | 0 | 22.03 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 110ms | 114ms | 122ms |

## Vivacidade

- Blocos durante o experimento: 333
- Maior tempo sem bloco novo durante a carga: 251ms (a partir de 19.25s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 335 alturas, 1005 comparações |
| Sem duplicação | ok | 663 transações distintas |
| Confirmadas estão na cadeia | ok | 661 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
