# Experimento: calado-r1

- Início: 2026-12-11T10:11:41-03:00 (unix ms 1796994701981; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 279 | 279 | 0 | 0 | 0 | 4.65 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 93ms | 3.119s | 3.124s |

## Vivacidade

- Blocos durante o experimento: 73
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 56.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 75 alturas, 225 comparações |
| Sem duplicação | ok | 283 transações distintas |
| Confirmadas estão na cadeia | ok | 279 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
