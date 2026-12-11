# Experimentos de falha (fase 8)

Cada experimento roda o `coincoin-exp` contra a rede enquanto uma falha é injetada por fora
(queda, partição, atraso, nó bizantino). A ferramenta não injeta falhas: só gera carga, mede
e confere.

## Como rodar

Com a rede no ar e **nova** (gênese padrão, sem outras transações), de dentro de `node/`:

```
go run ./cmd/coincoin-exp -label base -duration 30s
```

Os resultados vão para `experiments/resultados/<label>-<data>/`:

- `txs.csv`: uma linha por transação: worker, hash, nonce, quando foi enviada e concluída
  (ms desde o início da carga), latência, resultado, altura, tentativas e o nó que respondeu.
- `alturas.csv`: o `/health` de cada nó a cada 250 ms (`-sample`).
- `resumo.md`: contagens, latência p50/p95/máxima, maior tempo sem bloco e a conferência.

A saída é 0 se os invariantes valem, 1 se algum foi violado e 2 se o experimento não rodou.
Com `-summary arquivo.csv`, cada rodada acrescenta uma linha com seus números a esse CSV.

## Experimentos

| Script | Fase | O que faz |
|---|---|---|
| `linha-de-base.sh` | 8b | Rede saudável no Docker, 1 a 16 workers, 3 repetições; cada rodada numa rede nova (`down -v`) |
| `quedas.sh` | 8c | 4 workers por 60 s; cenário `um` (n3 cai e volta) e `dois` (n3 e n4 caem, voltam um de cada vez); 3 repetições; guarda `eventos.csv` e `nos.log.gz` (leia com `zgrep`) |
| `particoes.sh` | 8d | `iptables DROP` entre grupos dos 10 s aos 30 s: `meio` ({n1,n2} \| {n3,n4}) e `isolado` ({n1,n2,n3} \| {n4}); 3 repetições |

O comum dos scripts de falha (rede nova, injeção no tempo certo, logs, `eventos.csv`) fica em `lib.sh`.

## Resultados

- 8b, linha de base: `resultados/linha-de-base-20261210-162222/analise.md`. Até 16 workers a
  vazão cresce linear (≈ 12 confirmadas/s por worker, 188/s com 16) e a latência fica em
  ~90 ms (p95 ~110 ms), dominada pelo `IdleCheckInterval` de 100 ms; invariantes ok nas 15 rodadas.
- 8c, quedas: `resultados/quedas-20261210-164114/analise.md`. Com 1 nó fora a cadeia anda com
  paradas de ~3,1 s a cada 4 alturas (proponente morto); com 2 fora ela para sem divergir e
  volta ~5,7 s depois do quórum voltar (reconexão + sincronização); invariantes ok nas 6 rodadas.

## O que é medido

- **Carga em laço fechado:** cada worker tem a própria conta (semente
  `coincoin/exp/remetente/<i>`, abastecida pela torneira) e só envia a próxima transferência
  depois que a anterior confirma. Mais workers = mais carga.
- **Latência de confirmação:** do primeiro envio até `GET /tx/{hash}` responder `confirmed`.
  A resolução é o `-poll` (padrão 100 ms): valores abaixo disso não são medidos.
- **Failover do cliente:** erro de rede passa para o próximo nó; 404 faz reenviar os mesmos
  bytes (envio idempotente). O worker fica no nó que funcionou.

## O que é conferido no fim

Depois que os nós no ar param na mesma altura (até 30 s), a ferramenta lê de cada um a cadeia
inteira e os saldos das contas do experimento.

| Verificação | Tipo | Falhou quer dizer |
|---|---|---|
| Acordo | invariante | dois nós honestos com blocos diferentes na mesma altura |
| Sem duplicação | invariante | uma transação aplicada duas vezes |
| Confirmadas estão na cadeia | invariante | o nó disse `confirmed` e o bloco não a tem |
| Conservação dos saldos | invariante | CC criado ou destruído |
| Coleta | aviso | algum nó fora do ar no fim ou alturas diferentes: conferido só o que deu |

A conservação soma só a torneira e as contas do experimento; por isso a rede precisa ser nova.
