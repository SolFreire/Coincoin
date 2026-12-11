# 8f — Validadores bizantinos sob carga

## Método

- Data: 2026-12-11. macOS 26.6.2, Apple M5, OrbStack (Docker 29.8.2, kernel Linux 7.2.12).
  4 nós, `coincoin-exp` com 4 workers em laço fechado por 60 s, `-poll 20ms`, `-drain 40s`.
  3 cenários × 3 repetições, cada rodada numa rede nova. Mac na tomada, `caffeinate` ligado;
  os eventos ocorreram no máximo 113 ms depois do planejado (`atrasou_ms`).
- O comportamento bizantino é escolhido na subida (`-byzantine`, via `BIZANTINO_N3`/`_N4` no
  `docker-compose.yml`) e vale **a rodada inteira**. As marcas aos 10 s e 40 s em `eventos.csv`
  não mudam nada: só alinham a janela do `janela.py` com a dos outros experimentos.
- Comparação: linha de base do 8b com 4 workers, 54,1 confirmadas/s, p95 ~110 ms; queda de um
  validador no 8c, 4,5 confirmadas/s na janela.

| Cenário | Bizantinos | Comportamento |
|---|---|---|
| `calado` | n4 (f = 1) | `silent`: acompanha a cadeia, nunca propõe nem vota |
| `equivoca` | n4 (f = 1) | `equivocate`: duas propostas por rodada, uma para cada metade dos pares; cada voto verdadeiro para metade e o oposto para a outra |
| `dois` | n3 e n4 (f + 1 = 2) | os dois `equivocate`, além do que o protocolo garante tolerar |

## Resultados

**Invariantes ok nas 9 rodadas** (36 verificações), inclusive no `dois`. Nenhuma transação
falhou nem ficou sem confirmação.

| Rodada | Confirmadas/s (60 s) | p50 | p95 | Máxima | Blocos | Maior parada | Equivocações detectadas* |
|---|---|---|---|---|---|---|---|
| calado-r1 | 4,65 | 92 ms | 3,12 s | 3,12 s | 73 | 3,25 s | 0 |
| calado-r2 | 4,55 | 95 ms | 3,12 s | 3,13 s | 70 | 3,25 s | 0 |
| calado-r3 | 4,57 | 109 ms | 3,13 s | 3,13 s | 70 | 3,25 s | 0 |
| equivoca-r1 | 35,5 | 47 ms | 100 ms | 2,05 s | 542 | 2,25 s | 800 |
| equivoca-r2 | 27,2 | 90 ms | 118 ms | 2,13 s | 421 | 2,25 s | 587 |
| equivoca-r3 | 30,1 | 72 ms | 106 ms | 2,17 s | 451 | 2,25 s | 530 |
| dois-r1 | 12,5 | 106 ms | 2,12 s | 5,14 s | 194 | 5,25 s | 866 |
| dois-r2 | 19,3 | 73 ms | 2,08 s | 2,13 s | 305 | 2,25 s | 1208 |
| dois-r3 | 17,1 | 95 ms | 2,09 s | 5,13 s | 257 | 5,25 s | 980 |

\* Na janela de 10–40 s, somando os logs dos 4 nós (`janela.csv`).

Propostas duplas do n4 e rodada em que o n1 decidiu (60 s inteiros, contado nos logs):

| Rodada | Propostas duplas | n1 decidiu na rodada 0 | n1 precisou de rodada > 0 |
|---|---|---|---|
| equivoca-r1 | 136 | 522 | 17 |
| equivoca-r2 | 105 | 409 | 13 |
| equivoca-r3 | 113 | 439 | 13 |
| dois-r1 | 105 (só n4) | 176 | 19 |

## Interpretação

**`calado` — um validador calado custa o mesmo que um morto.** 4,6 confirmadas/s, contra 4,5
com a queda do 8c. Nas alturas em que o n4 é o proponente, os outros esperam o
`TimeoutPropose` (2 s), votam nil e vão para a rodada 1 (~3,1 s no total: o p95). Nas outras três
alturas, n1, n2 e n3 formam o quórum de 3 sem ele, em ~100 ms. O detector de falhas não
suspeitou de nada (zero suspeitas): o n4 continua respondendo heartbeats. Ficar calado no
consenso é indistinguível, para os outros, de estar lento, e nenhum dos dois é detectado.

**`equivoca` — f = 1: a segurança se mantém e a mentira deixa prova.** O n4 mandou duas
propostas diferentes em 105–136 alturas. Em ~87% delas a decisão saiu mesmo assim na rodada 0 (estimativa: todas as rodadas > 0 do n1
contadas como falhas dessas alturas):
com 3 pares, uma das versões chega a dois honestos, que com o voto do próprio n4 a eles formam
3 prevotes. Nas outras, nenhuma versão juntou 2f + 1 e os nós precisaram de uma rodada nova
(~2 s: o p95 ficou em ~100 ms, a máxima em ~2,1 s). Nenhuma divergência.

Cada mensagem conflitante é **assinada**: os nós registraram 530–800 equivocações, com as duas
assinaturas. É a responsabilização (*accountability*) do BFT: o bizantino não consegue quebrar a
segurança com f = 1, e quando tenta, deixa prova criptográfica contra si.

A vazão (27–36/s) ficou abaixo da linha de base (54/s), mais do que as 13–17 rodadas extras
explicam sozinhas. A causa não foi investigada. Hipóteses: o custo de verificar e registrar
centenas de mensagens conflitantes, e alturas atrasadas sem chegar a uma rodada nova.

**`dois` — f + 1: a garantia acaba, mas este ataque não a explora.** Com dois equivocadores, a
vazão caiu para 12–19/s e as paradas foram até 5,25 s (duas rodadas perdidas seguidas), **mas
não houve divergência em nenhuma das 3 rodadas**. Isso **não** prova que o sistema tolera 2
bizantinos. Prova só que este comportamento não é um ataque à segurança:

- Com n = 4, dois quóruns de 3 se cruzam em pelo menos 2 nós. Com f = 1, o cruzamento sempre tem
  um honesto, que não vota em dois blocos, e por isso duas decisões diferentes são impossíveis.
  Com 2 bizantinos, o cruzamento pode ser só de bizantinos.
- Um ataque de verdade seria **coordenado**: n3 e n4 mandariam o bloco A e votos para A só ao
  n1, e o bloco B e votos para B só ao n2. Cada honesto veria 3 votos e decidiria um bloco
  diferente.
- O nosso equivocador divide os pares em metades fixas, sem combinar com o outro bizantino. Além
  disso, os honestos repassam as mensagens (`relay`), então as duas versões acabam se encontrando
  e nenhum quórum conflitante se forma.

O resultado é a diferença entre um limite teórico ("não se garante") e um comportamento
observado ("não aconteceu").

## Limitações

- O bizantino vale a rodada inteira; não há "antes" e "depois" dentro da rodada. A comparação
  é com o 8b e o 8c.
- Só dois comportamentos (`silent`, `equivocate`), e nenhum ataque coordenado entre bizantinos.
- O cliente não fala só com nós honestos: os workers que começam no n3 ou no n4 usam a API de um
  bizantino. O comportamento bizantino é só no consenso; a API desses nós continua honesta.
- 3 repetições por cenário.

## Sugestões (não implementadas)

- Um modo `-byzantine fork` coordenado (dois bizantinos combinando quem recebe qual bloco),
  para mostrar a perda de segurança com f + 1 e o certificado de cada lado. É código de
  ataque só para o laboratório, e pede ADR.
- Usar as provas de equivocação já registradas: excluir ou punir o validador. Muda o conjunto de
  validadores, então pede ADR.
