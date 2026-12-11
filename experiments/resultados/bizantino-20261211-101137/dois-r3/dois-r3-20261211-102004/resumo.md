# Experimento: dois-r3

- Início: 2026-12-11T10:20:04-03:00 (unix ms 1796995204740; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1023 | 1023 | 0 | 0 | 0 | 17.05 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 96ms | 2.091s | 5.127s |

## Vivacidade

- Blocos durante o experimento: 257
- Maior tempo sem bloco novo durante a carga: 5.25s (a partir de 27.001s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 259 alturas, 777 comparações |
| Sem duplicação | ok | 1027 transações distintas |
| Confirmadas estão na cadeia | ok | 1023 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
