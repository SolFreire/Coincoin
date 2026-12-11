# Experimento: extremo-r1

- Início: 2026-12-11T07:47:01-03:00 (unix ms 1796986021444; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1722 | 1722 | 0 | 0 | 0 | 28.70 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 86ms | 108ms | 30.181s |

## Vivacidade

- Blocos durante o experimento: 441
- Maior tempo sem bloco novo durante a carga: 25s (a partir de 16s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 442 alturas, 1326 comparações |
| Sem duplicação | ok | 1726 transações distintas |
| Confirmadas estão na cadeia | ok | 1722 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
