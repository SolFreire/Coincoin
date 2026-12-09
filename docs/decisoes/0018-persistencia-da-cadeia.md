# 0018 — Persistência da cadeia em um log de blocos

- Status: aceita
- Data: 2026-12-09

## Contexto e problema
Até o F5d a cadeia vivia só em memória: um nó que reiniciava voltava ao gênese e dependia dos
outros para recuperar tudo. Se todos caíssem juntos, a cadeia sumia. O produtor tinha um
risco pior: se ele anunciasse um bloco, caísse e voltasse sem ele, montaria **outro** bloco na
mesma altura, e a rede teria duas versões da história.

## Critérios de decisão
- Nada que o nó já anunciou ou repassou pode ser esquecido depois de uma queda.
- Uma queda no meio de uma escrita não pode impedir o nó de subir.
- Corrupção real (fora do fim do arquivo) não pode passar despercebida.
- Só biblioteca padrão (ADR 0002) e um formato que dê para ler com `cat`.

## Opções consideradas
- **Log só de acréscimo com os blocos, refeito no início**
- Fotografia do estado (saldos e nonces) a cada bloco
- Banco embutido (SQLite, bbolt, Pebble)

## Decisão
Cada nó grava em `<data>/<id>/blocks.log` uma linha por bloco: `CRC-32C em hex`, espaço,
JSON do bloco. A ordem em `Produce` e ao receber um bloco é:

1. `ledger.Check`: valida o bloco numa cópia do estado;
2. `store.Append`: grava a linha e faz `fsync`;
3. `ledger.Commit`: troca o estado em memória;
4. só então tira as transações do pool e anuncia ou repassa o bloco.

Ao subir, o nó lê o log e **refaz** cada bloco pelo `ledger.Append`, com a validação
completa. Também:

- **Fim rasgado:** uma última linha sem `\n` ou com CRC errado é uma escrita interrompida;
  o arquivo é cortado no último registro bom e o nó sobe.
- **Corrupção no meio:** um registro ruim seguido de outros é corrupção, e o nó se recusa a
  subir.
- **Gênese:** o arquivo `genesis` guarda a impressão dos saldos iniciais; dados de outro
  gênese impedem a subida. (Com o ADR 0019 o replay também recusaria, mas o arquivo dá uma
  mensagem clara antes de ler a cadeia.)
- **Trava:** `flock` no log; um segundo processo na mesma pasta não abre.
- **Falha de escrita:** o arquivo volta ao tamanho anterior. Falha de `fsync` deixa o log
  inutilizável até reiniciar, porque depois dela não se sabe o que chegou ao disco.

### Consequências
- Positivas: o nó volta à mesma altura e aos mesmos saldos depois de `kill -9`, e só pede
  aos pares o que perdeu enquanto estava fora.
- Positivas: o produtor nunca anuncia um bloco que não está no disco.
- Negativas: um `fsync` por bloco, feito com a trava da réplica (as leituras da API esperam
  alguns milissegundos).
- Negativas: refazer a cadeia inteira a cada início fica lento com milhões de blocos; o
  remédio (fotografias periódicas) fica para quando for preciso.

## Prós e contras das opções
### Log de blocos e replay
- Bom, porque os blocos já são a fonte da verdade e o estado é derivado deles (máquina de
  estados determinística): gravar só os blocos não tem como divergir do estado.
- Bom, porque o replay revalida tudo, então um arquivo adulterado não entra.
- Ruim, porque o início fica proporcional ao tamanho da cadeia.
### Fotografia do estado
- Bom, porque o início é imediato.
- Ruim, porque são dois dados que podem discordar (estado e blocos), e o histórico e os
  recibos continuariam precisando dos blocos.
### Banco embutido
- Bom, porque resolve atomicidade, índices e compactação.
- Ruim, porque é dependência externa (ADR 0002) e esconde justamente o que o projeto quer
  ensinar.

## Conceito de Sistemas Distribuídos
**Durabilidade antes de comunicar:** um nó só promete aos outros (anunciando um bloco) o
que já está em armazenamento estável, a mesma regra que Raft e Paxos usam ao gravar o voto
antes de responder. **Recuperação por replay:** como a transição de estado é determinística,
o log de entradas basta para reconstruir a réplica. **Modelo de falha crash-recovery:** um
processo que cai e volta é diferente de um que cai para sempre; ele precisa lembrar do que
fez antes da queda.
