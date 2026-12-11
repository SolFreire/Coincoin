# Experimento: meio-r1

- Início: 2026-12-11T06:28:30-03:00 (unix ms 1796981310891; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2648 | 2648 | 0 | 0 | 0 | 44.13 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 65ms | 107ms | 22.213s |

## Vivacidade

- Blocos durante o experimento: 670
- Maior tempo sem bloco novo durante a carga: 22.001s (a partir de 10.251s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 671 alturas, 2013 comparações |
| Sem duplicação | ok | 2652 transações distintas |
| Confirmadas estão na cadeia | ok | 2648 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
