# 0020 — Consenso bizantino

- Status: aceita (substitui o produtor provisório do ADR 0016)
- Data: 2026-12-10

## Contexto e problema
Até aqui, um produtor fixo (n1) montava todos os blocos (ADR 0016). Isso deixava quatro
problemas registrados: se n1 cai, a cadeia para (vivacidade); n1 escolhe o que entra
(censura); n1 pode mandar blocos diferentes a nós diferentes (equivocação); e o campo
`producer` não é assinado (identidade). Como decidir cada bloco entre os quatro nós de
modo que até f = 1 deles possa mentir sem separar os outros?

## Critérios de decisão
- **Segurança sempre:** dois nós honestos nunca aplicam blocos diferentes na mesma altura,
  mesmo com rede lenta, partida ou com um validador bizantino.
- **Vivacidade quando a rede colabora:** com 3 dos 4 honestos se falando, a cadeia anda.
- Ninguém aceita um bloco só porque um par mandou: a decisão precisa ser verificável.
- Implementável à mão em Go, só com a biblioteca padrão (ADR 0002), e legível para estudo.

## Opções consideradas
- **Tendermint** (Buchman, Kwon e Milosevic, 2018): rodadas com proponente, prevote e
  precommit, trava (*lock*), prazos crescentes
- PBFT (Castro e Liskov, 1999): três fases e troca de visão (*view change*) separada
- HotStuff: três fases encadeadas, líder estável
- Prova de trabalho (a blockchain anterior): a cadeia mais longa vence

## Decisão
**Tendermint**, seguindo o algoritmo 1 do artigo, em `node/internal/consensus`.

- **Validadores e quórum.** O conjunto é fixo (`-validators`, padrão: o nó e os pares).
  f = ⌊(n−1)/3⌋ e quórum = n − f; com n = 4, f = 1 e quórum = 3. Um nó fora do conjunto
  não vota, só acompanha a cadeia.
- **Chaves.** Cada validador assina com ECDSA P-256. No laboratório, a chave de `nX` vem da
  semente pública `coincoin/validador/nX`, como a da torneira (ADR 0014).
- **Proponente** da altura h, rodada r: o validador de índice (h + r) mod n, na ordem dos ids.
- **Mensagens** `proposal` (bloco + `validRound`), `prevote` e `precommit` (hash ou nil),
  todas assinadas. O prefixo do que é assinado separa os tipos: um prevote nunca vale como
  precommit.
- **Regras:** prevote no bloco proposto se for válido e eu não estiver travado em outro;
  com 2f+1 prevotes num bloco, travo nele e faço precommit; com 2f+1 precommits num bloco,
  ele está decidido. Prazos de 2 s (proposta), 1 s (prevote) e 1 s (precommit), mais 0,5 s
  por rodada. f+1 mensagens de uma rodada à frente fazem o nó saltar para ela.
- **Certificado de commit.** O bloco decidido leva os 2f+1 precommits no campo `commit`,
  fora do hash. A sincronização (`block`, `getblocks`) só aceita bloco com certificado
  válido, de qualquer par: quem entregou não importa.
- **Repasse.** Cada nó repassa uma vez cada proposta ou voto novo; o próprio nó reenvia o
  que disse a cada 1 s enquanto a altura não fecha.
- **Equivocação.** Dois votos diferentes do mesmo validador na mesma rodada são apontados no
  log com os dois hashes (`equivocação detectada`). O voto conta para cada bloco que ele
  assinou; a proposta em que o nó vota é a primeira que chegou, mas os outros blocos
  assinados pelo proponente da rodada ficam guardados.
- **Sem blocos vazios.** Um validador só começa uma altura quando tem transação aplicável
  no pool ou quando recebe uma mensagem de consenso dela. Um proponente sem nada a propor
  deixa o prazo correr e a vez passa adiante.
- **Validade com relógio.** No voto, um bloco com horário mais de 30 s no futuro é inválido.
  No certificado, não: um bloco decidido vale sem depender do relógio de quem o recebe.
- **Modo bizantino para experimentos** (`-byzantine`): `silent` não envia nada de consenso;
  `equivocate` manda duas propostas na mesma rodada e, em cada voto, o voto real a metade
  dos pares e o oposto à outra metade.

### Consequências
- Positivas: qualquer 3 dos 4 decidem; derrubar n1 não para mais a cadeia.
- Positivas: um bloco na cadeia é prova de decisão; o campo `producer` passa a ser só
  informativo (quem propôs na rodada).
- Positivas: equivocação deixa evidência assinada no log; numa rede real, seria motivo de
  punição.
- Negativas: **chaves de laboratório são públicas.** Quem conhece a semente assina como
  qualquer validador. Numa rede real, cada validador gera a própria chave e só a pública é
  configurada. O código do consenso já recebe um `ValidatorSet` de chaves públicas e uma
  chave privada: trocar a origem das chaves não mexe no protocolo.
- Negativas: o `hello` da camada p2p continua sem autenticação (ADR 0011). O consenso não
  depende dele, porque confere a assinatura de cada voto, mas um impostor ainda pode ocupar
  uma conexão.
- Negativas: o conjunto de validadores é fixo; mudar exige reiniciar todos com a mesma lista.
- Negativas: a trava e o `validRound` não são gravados em disco. Um validador que reinicia
  no meio de uma altura pode votar diferente do que já votou nela. Com um só nó reiniciando,
  ele conta como o f; com mais, a segurança não está garantida.
- Negativas: sem prova de que mensagens antigas foram entregues, um nó isolado só volta pela
  sincronização de blocos, depois que os outros já decidiram.

## Prós e contras das opções
### Tendermint
- Bom, porque a troca de proponente é só "nova rodada": não há protocolo separado de troca
  de visão.
- Bom, porque o algoritmo cabe numa página e cada regra vira um `if` com as linhas citadas.
### PBFT
- Ruim, porque o *view change* é a parte mais difícil e mais propensa a erro de implementar.
### HotStuff
- Ruim, porque o ganho (comunicação linear com assinaturas agregadas) não aparece com 4 nós
  e exige criptografia que a biblioteca padrão não tem.
### Prova de trabalho
- Ruim, porque a finalidade é probabilística: um bloco pode ser desfeito. Com partição, os
  dois lados seguem minerando e um deles perde tudo ao se reencontrarem.

## Conceito de Sistemas Distribuídos
**Consenso tolerante a falhas bizantinas sob sincronia parcial.** Pelo FLP, nenhum protocolo
determinístico garante decisão num sistema assíncrono com uma falha. O Tendermint escolhe
**segurança sempre** (interseção de quóruns: dois quóruns de n − f se cruzam em f + 1 nós,
e um deles é honesto) e **vivacidade quando a rede estabiliza** (prazos que crescem até
passar da demora real).

Experimentos em `consensus/engine_test.go` e `service/service_test.go`:
- 3 de 4 no ar decidem; 2 de 4 não decidem nada até o terceiro voltar;
- partição 2 × 2: nenhum lado decide, e nenhum diverge (CAP: consistência em vez de
  disponibilidade); ao juntar, a cadeia segue;
- um equivocador: os honestos detectam e continuam decidindo os mesmos blocos.

**Replicação de máquina de estados:** o consenso decide a ordem; cada nó aplica os mesmos
blocos na mesma ordem e chega ao mesmo estado.
