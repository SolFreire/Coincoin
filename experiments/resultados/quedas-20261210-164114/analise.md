# 8c — Quedas (crash-recovery)

- Data: 2026-12-10. Docker Desktop (macOS), 4 nós, `coincoin-exp` com 4 workers por 60 s,
  `-poll 20ms`. 2 cenários × 3 repetições, cada rodada numa rede nova.
- Queda = `docker compose kill` (SIGKILL); volta = `docker compose start` com o mesmo volume.
- Por rodada: `eventos.csv` (instante de cada queda e volta, na régua dos CSVs), `nos.log.gz`
  (logs dos 4 nós) e a pasta do `coincoin-exp`. Tabela geral em `rodadas.csv`.
- Linha de base com 4 workers (8b): 54,1 confirmadas/s, p95 112 ms, nenhuma parada.

| Cenário | Plano |
|---|---|
| `um` | n3 cai aos 10 s e volta aos 35 s (fica 1 = f nó fora) |
| `dois` | n3 cai aos 10 s, n4 aos 20 s; n3 volta aos 35 s, n4 aos 45 s (2 > f fora por 15 s) |

## Resultados

| Rodada | Confirmadas/s | p95 | Máxima | Paradas > 2,5 s | Maior parada | n3 em dia após voltar |
|---|---|---|---|---|---|---|
| um-r1 | 33,9 | 114 ms | 3,1 s | 8 | 3,25 s | 1,5 s |
| um-r2 | 42,3 | 111 ms | 3,1 s | 8 | 3,25 s | 1,3 s |
| um-r3 | 34,2 | 113 ms | 3,1 s | 8 | 3,25 s | 1,4 s |
| dois-r1 | 20,2 | 117 ms | 20,7 s | 6 | 20,7 s | 4,7 s |
| dois-r2 | 21,7 | 116 ms | 26,9 s | 4 | 26,7 s | 4,1 s |
| dois-r3 | 22,5 | 112 ms | 20,7 s | 6 | 20,7 s | 4,7 s |

**Invariantes ok nas 6 rodadas** (acordo, sem duplicação, confirmadas na cadeia,
conservação). Nenhuma transação falhou nem ficou sem confirmação: as que estavam em voo durante
a parada confirmaram depois (é a latência máxima de 20–27 s).

## Leitura

1. **Com 1 nó fora (= f), a cadeia anda, aos solavancos.** A cada 4 alturas o proponente da
   rodada 0 é o nó morto ((h + r) mod 4). Os outros esperam o prazo da proposta (2 s), votam
   nil, e o prazo do precommit (1 s) abre a rodada 1: **~3,1 s por altura perdida**, 8 vezes em
   25 s de queda. Nas outras 3 alturas, nada muda. Vazão de 34–42/s contra 54/s da linha de base.
2. **Com 2 nós fora (> f), a cadeia para e não diverge.** Nenhum bloco entre ~20 s e ~41 s, e o
   acordo vale no fim. Os logs mostram que n1 e n2 **ficam na rodada 0**: o prazo do prevote só
   começa depois de 2f + 1 prevotes, e com 2 de 4 isso nunca acontece. As rodadas não se
   acumulam: a parada não deixa o sistema mais lento para voltar.
3. **A volta do quórum custa ~5,7 s (r1 e r3) e ~11 s (r2).** Com o n3 de volta aos 35,3 s:
   - a cadeia local volta do disco em ~10 ms (`cadeia refeita do disco altura=121`);
   - ~1,5 s até n1 e n2 religarem para o n3 (o backoff de reconexão vai até 5 s,
     `p2p.MaxBackoff`);
   - ~3 s até o primeiro bloco chegar pela sincronização: com a cadeia parada não há bloco
     novo para revelar o atraso, então o n3 espera o anúncio periódico `tip`
     (`replica.StatusInterval` = 5 s);
   - ~1 s para decidir a altura parada com 3 votos.
   Em r2 a altura parada caiu de forma que o proponente da rodada 1 era o n4, ainda morto:
   mais uma rodada perdida (~4 s). É a rotação, não a queda em si.
4. **No cenário `um`, o n3 alcança os outros em ~1,4 s**, mais rápido que no `dois` (~4,5 s). A
   explicação provável: com a cadeia andando, as mensagens do consenso da altura atual revelam
   ao n3 que ele está atrasado logo que a conexão volta; com a cadeia parada, só o `tip` de
   5 em 5 s revela.

## Conceitos

- **Segurança × vivacidade sob falhas:** com até f quedas as duas valem; com mais de f, a
  vivacidade some e a segurança continua (escolha de consistência, como no CAP).
- **Crash-recovery:** quem volta usa o disco (ADR 0018) e só busca o que perdeu.
- **Sincronia parcial:** o sistema nunca decide errado por causa de um prazo, mas cada prazo que
  expira custa tempo; o custo de um proponente morto é o prazo da proposta.

## Limitações

- Mesma máquina e rede virtual do Docker: sem perda nem atraso de rede.
- Só o n3 e o n4 caem; o efeito depende de qual nó é proponente em cada altura (rotação), e
  por isso as repetições variam (r2).
- 3 repetições por cenário: suficiente para ver o padrão, pouco para estatística fina.
