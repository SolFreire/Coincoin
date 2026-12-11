# Nó (Coincoin) — instruções para o Claude Code

## Papel
Nó validador: conversa com os outros nós por TCP, mantém a cadeia, participa do consenso
bizantino (n = 4, f = 1, quórum 2f + 1) e atende o app pela API HTTP de `api/contrato.md`.

## Plataforma
- Go (versão em `go.mod`), módulo `github.com/SolFreire/Coincoin/node`.
- Só biblioteca padrão para rede, P2P e consenso (ADR 0002). Dependência externa só com ADR.
- Binário em `cmd/coincoin-node`; pacotes em `internal/` (não importáveis de fora).

## Rede
- Nada que chega da rede é confiável: toda leitura tem limite de tamanho e prazo (deadline).
- O nó escuta em loopback (`127.0.0.1`) por padrão. Escutar em outra interface é decisão
  explícita: dentro do Docker (fase 4) e na demonstração em LAN (fase 10).
- Toda operação de rede recebe um `context.Context` e para quando ele é cancelado.

## Convenções
- Valores monetários em `uint64`. Nunca ponto flutuante.
- Assinaturas e chaves seguem `api/contrato.md` e são conferidas com `testvectors/`.
- Logs com `log/slog`, sempre com o id do nó.
- Nomes no código em inglês; mensagens de erro e logs em português.
- Testes com `go test -race ./...` antes de considerar uma tarefa concluída.
- `gofmt` e `go vet` sem avisos.

## Estrutura (alvo)
```
cmd/coincoin-node/   binário: lê flags, liga as camadas, trata Ctrl+C
cmd/coincoin-tx/     ferramenta de teste: assina uma transferência e envia ao POST /tx
cmd/coincoin-exp/    experimentos (fase 8): carga, latência de confirmação e invariantes
internal/config/     flags -id, -listen, -api, -data, -peers, -validators, -byzantine
internal/wire/       framing (4 bytes + JSON) e envelope {type, payload} — ADR 0010
internal/p2p/        conexões entre nós, hello, ping/pong, detector de falhas — ADR 0011
internal/gossip/     (fase 4) difusão de transações e blocos
internal/chain/      transações (Verify), bloco, hash do cabeçalho e raiz Merkle — ADR 0015
internal/ledger/     cadeia + estado + recibos: valida e aplica blocos, monta bloco
internal/replica/    cadeia local: aplica blocos decididos, block/getblocks/tip — ADR 0016
internal/service/    liga p2p, gossip, réplica, consenso e API; roteia a Inbox por tipo
internal/state/      contas, saldos, nonces e gênese — ADR 0014
internal/store/      log de blocos em disco (CRC, fsync, recuperação, trava) — ADR 0018
internal/consensus/  Tendermint: validadores, propostas, votos, quórum, rodadas, certificado — ADR 0020
internal/api/        servidor HTTP do contrato (todos os endpoints)
internal/experiment/ cliente HTTP, carga em laço fechado, coleta e conferência da fase 8
scripts/             rede-local.sh: sobe N nós no loopback
```

## Camada p2p (o que as camadas de cima podem assumir)
- Uma conexão TCP por par; o nó de menor id disca. Reconexão automática com backoff.
- `Send`, `Broadcast` e `Inbox` são a interface inteira. `hello`, `ping` e `pong` são internos.
- Entrega **não é garantida**: o que é enviado a um par desconectado, ou durante a queda,
  se perde. Quem precisa de garantia (gossip, sincronização) reenvia por conta própria.
- O id em `Envelope.From` é o declarado no hello, **ainda não autenticado** (até a fase 7).
- O estado de um par (`conectado`, `suspeito`, `desconectado`) é opinião local deste nó.

## Gossip (o que as camadas de cima podem assumir)
- Mensagem `tx`: o payload é o envelope do contrato (`payload`, `signature`, `publicKey` em
  base64). ADR 0012.
- Uma transação só é guardada e repassada depois de `chain.Verify`; inválidas morrem no
  primeiro nó que as recebe, e **não** são lembradas (para não bloquear a versão verdadeira).
- Cada nó repassa cada transação uma vez, a todos os pares conectados menos quem a enviou.
- O pool tem limite (`Options.MaxPool`); cheio, descarta a mais antiga.
- `Submit` é a entrada de transações locais (a API HTTP da fase 5 vai usá-la).
- Antientropia (ADR 0013): ao ver um par conectar, e a cada `InventoryInterval`, o nó manda
  `inv` com os hashes do pool; o par responde `getdata` com os que faltam e recebe `tx`.
  Listas têm no máximo `MaxInventory` hashes; listas maiores ou malformadas são ignoradas.
- Garantia: uma transação que está no pool de algum nó chega, em algum momento, a todo nó
  que fique conectado a ele (convergência eventual), desde que não seja descartada antes.

## Estado (o que as camadas de cima podem assumir)
- `state.New(state.DefaultGenesis())`: torneira com 1 000 000 CC, chave de teste da semente
  `coincoin/genesis/torneira`. ADR 0014.
- `Apply` é determinístico e não é seguro para uso concorrente: quem o chama serializa.
- Nonce errado → `ErrInvalidNonce`, estado intacto. Saldo insuficiente → `Outcome` com
  `INSUFFICIENT_FUNDS`, nonce gasto. A soma dos saldos nunca muda.
- `Clone` permite aplicar um bloco numa cópia e só trocar se ele inteiro for válido.

## Ledger (o que as camadas de cima podem assumir)
- `Append` valida o bloco inteiro (forma, encadeamento, horário, cada transação, nonces) numa
  cópia do estado; recusado, nada muda. Não é seguro para uso concorrente.
- `Build` monta um bloco válido a partir de candidatos em qualquer ordem: ordena os nonces de
  cada conta, guarda os que vêm depois de um buraco e descarta os já confirmados.
- O bloco 0 tem como `previous` a impressão dos saldos iniciais (`Genesis.Fingerprint()`):
  outro gênese, outra cadeia. ADR 0019.
- `Receipt(hash)` diz em que bloco a transação entrou e se confirmou ou falhou.
- `History(endereço, before, limit)` lista as confirmadas da conta, da mais nova para a mais
  antiga, sem cortar um bloco ao meio (a página pode passar de `limit`).

## Réplica (o que as camadas de cima podem assumir)
- Não decide nada: aplica blocos que o consenso decidiu (`Decide`) ou que chegam pela
  sincronização com certificado válido (`Verifier`, que é `ValidatorSet.VerifyCommit`).
- `BuildProposal`, `CheckProposal` e `HasPending` servem ao consenso e não mudam o estado.
- `Height`, `TipHash`, `Account`, `Receipt`, `Settled`, `Block`, `Latest` e `History` são
  seguros para uso concorrente.
- Um nó atrasado alcança os outros pelo anúncio `tip` e por `getblocks`.

## Consenso (o que as camadas de cima podem assumir)
- Tendermint, algoritmo 1 do artigo (ADR 0020). Quórum = n − f; com 4 validadores, 3.
- Uma goroutine (`Engine.Run`) é dona de todo o estado do consenso; nada ali usa lock.
- Segurança: dois nós honestos nunca decidem blocos diferentes na mesma altura. Vivacidade:
  com n − f validadores honestos se falando, a cadeia anda; sem isso, para sem divergir.
- Um validador só começa uma altura quando tem transação aplicável ou recebe voto dela: sem
  blocos vazios.
- Todo bloco decidido leva o certificado (`chain.Block.Commit`, fora do hash).
- Chaves de laboratório: semente `coincoin/validador/<id>` (públicas; só para a disciplina).
- A trava não é gravada em disco: reiniciar mais de f validadores no meio de uma altura
  tira a garantia de segurança dessa altura.
- `-byzantine silent|equivocate` só para experimentos; o log avisa em letras maiúsculas.

## Persistência (o que as camadas de cima podem assumir)
- `-data` (padrão `data`): cada nó usa `<data>/<id>/` com `blocks.log` e `genesis`.
  `-data ""` deixa o nó só em memória (é o que os testes usam).
- Ordem ao aceitar um bloco: `ledger.Check` → `store.Append` (com `fsync`) →
  `ledger.Commit` → anunciar. Bloco não gravado não é aplicado nem anunciado.
- Ao subir, o log é refeito pelo `ledger.Append` (validação completa). Um fim de arquivo
  rasgado é cortado com aviso; corrupção no meio, outro gênese ou pasta em uso por outro
  processo impedem a subida. ADR 0018.

## API HTTP
- `-api` escolhe o endereço (padrão `127.0.0.1:8081`, loopback como o `-listen`).
- Todos os endpoints de `api/contrato.md`. Entradas de caminho e de query são validadas
  (hash e endereço em hex minúsculo, `limit` de 1 a 100) antes de consultar a réplica.
- `POST /tx`: corpo limitado a 64 KiB. Ordem: envelope (`chain.Verify`) → já conhecida (200
  com o estado atual, inclusive `confirmed` ou `failed`) → nonce = confirmado + pendentes
  desta conta no pool (`INVALID_NONCE`) → valor ≤ saldo confirmado (`INSUFFICIENT_FUNDS`).
  É uma resposta antecipada: o bloco revalida tudo.
- `GET /tx/{hash}`: recibo da cadeia primeiro, depois o pool; senão 404 `TX_NOT_FOUND`.
- O servidor tem prazos de leitura e escrita e encerra junto com o nó.

## Como rodar
- Testes: `go test -race ./...` (de dentro de `node/`).
- Rede local: `scripts/rede-local.sh` (4 nós, API em 8081–8084) ou `scripts/rede-local.sh 3`.
  Os dados ficam em `node/data/` (fora do git); para recomeçar do gênese, apague a pasta.
- Enviar transação: `go run ./cmd/coincoin-tx -node http://127.0.0.1:8081 -amount 10`
  (sem `-nonce`, consulta o próximo em `GET /accounts`; só vê os confirmados, então duas
  seguidas antes do bloco precisam de `-nonce`).
- Experimento: `go run ./cmd/coincoin-exp -label base -duration 30s` contra uma rede nova;
  resultados em `experiments/resultados/`. Veja `experiments/README.md`.
- Docker: `deploy/docker-compose.yml` (4 nós, cada um com o volume `nX-data` em `/data`;
  `docker compose down -v` apaga os dados; dentro do contêiner o nó escuta em `0.0.0.0`,
  e só a API é publicada no host, em `127.0.0.1:8081–8084`). A imagem roda como `nobody`;
  o `iptables` e o `tc` (netem) dos experimentos rodam com `docker compose exec -u root` e `cap_add: NET_ADMIN`.
- Falhas: `pkill -9 -f 'coincoin-node -id n3'` (queda) e `pkill -STOP`/`-CONT` (par calado).
- Bizantino: `BIZANTINO=n4=equivocate scripts/rede-local.sh` (ou `n4=silent`); no Docker,
  `BIZANTINO_N4=equivocate docker compose -f deploy/docker-compose.yml up -d`. Procure
  `equivocação detectada` e `bloco decidido` nos logs.
