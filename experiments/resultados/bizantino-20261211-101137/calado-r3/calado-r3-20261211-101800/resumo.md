# Experimento: calado-r3

- Início: 2026-12-11T10:18:00-03:00 (unix ms 1796995080135; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 274 | 274 | 0 | 0 | 0 | 4.57 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 110ms | 3.127s | 3.134s |

## Vivacidade

- Blocos durante o experimento: 70
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 20.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 71 alturas, 213 comparações |
| Sem duplicação | ok | 278 transações distintas |
| Confirmadas estão na cadeia | ok | 274 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
