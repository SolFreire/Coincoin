# 0019 — O bloco 0 carrega a impressão dos saldos iniciais

- Status: aceita (altera o gênese do ADR 0015)
- Data: 2026-12-09

## Contexto e problema
No ADR 0015 o bloco 0 tinha `previous` com 64 zeros, e os saldos iniciais ficavam fora de
qualquer hash. No F5e, um teste refez uma cadeia sobre outro gênese e **não houve erro**: a
transferência da torneira continuava um bloco válido (sem saldo, ela só ficava `failed`). Dois
nós com saldos iniciais diferentes aceitariam os mesmos blocos, teriam o mesmo topo e chegariam
a saldos diferentes, sem nenhum sinal de que divergiram.

## Opções consideradas
- **Impressão dos saldos no `previous` do bloco 0**
- Impressão no `txRoot` do bloco 0
- Saldos iniciais como transações do bloco 0
- Só conferir a impressão no disco de cada nó (o que o ADR 0018 já fazia)

## Decisão
O `previous` do bloco 0 passa a ser o SHA-256 do texto `<endereço> <saldo>\n`, uma linha por
conta, em ordem crescente de endereço (formato exato em `api/contrato.md`). O cabeçalho não
muda de formato: só o valor de um campo.

### Consequências
- Positivas: gêneses diferentes dão blocos 0 diferentes, e o bloco 1 de um é recusado pelo
  outro com "não encadeia", tanto pela rede quanto no replay do disco.
- Positivas: o topo anunciado (`tip`) já identifica a história inteira, inclusive o começo.
- Negativas: dados gravados antes desta mudança não sobem mais (laboratório: apagar
  `node/data/` e os volumes do Docker).

## Prós e contras das opções
### No `previous`
- Bom, porque "o que vem antes do bloco 0" é justamente o estado inicial, e nenhum campo
  muda de significado nos outros blocos.
### No `txRoot`
- Ruim, porque o campo passaria a significar duas coisas, e `CheckShape`/Merkle teriam um
  caso especial.
### Saldos como transações
- Ruim, porque criaria um tipo de transação sem remetente e sem assinatura, uma exceção nas
  regras de validação só para o bloco 0.
### Só no disco
- Ruim, porque protege um nó contra os próprios dados antigos, mas não detecta dois nós com
  gêneses diferentes conversando.

## Conceito de Sistemas Distribuídos
Réplicas de uma máquina de estados só convergem se começarem do **mesmo estado inicial** e
aplicarem as mesmas entradas na mesma ordem. O hash encadeado garante a segunda parte; esta
decisão estende a garantia à primeira, transformando uma suposição ("todos têm o mesmo gênese")
em algo verificado a cada bloco.
