# Experimento: perda-r1

- Início: 2026-12-11T07:45:58-03:00 (unix ms 1796985958837; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2961 | 2961 | 0 | 0 | 0 | 49.35 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 86ms | 109ms | 1.006s |

## Vivacidade

- Blocos durante o experimento: 756
- Maior tempo sem bloco novo durante a carga: 750ms (a partir de 35.25s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 757 alturas, 2271 comparações |
| Sem duplicação | ok | 2965 transações distintas |
| Confirmadas estão na cadeia | ok | 2961 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
