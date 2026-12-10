# App iOS (Coincoin) — instruções para o Claude Code

## Papel
Carteira e cliente leve. Não guarda a cadeia nem participa do consenso. Guarda a chave
privada, assina transações localmente e consulta os nós pela API HTTP.

## Escopo e telas (ADR 0003)
- Duas abas em `UITabBarController`: **Carteira** e **Histórico**.
- Sheets (`UISheetPresentationController`): **Enviar**, **Receber** (QR code) e **detalhe da transação**.
- Onboarding (criar a chave) aparece uma vez, antes das abas.
- Explorer e Network **não** fazem parte do app; o estado do nó é só um indicador na Carteira.

## Plataforma e visual
- Alvo mínimo **iOS 26.0** (ADR 0004). Liquid Glass via componentes do sistema e `UIGlassEffect`,
  nunca blur feito à mão.
- Cores, tipografia e componentes seguem `docs/design-system.md`. Cores pelos símbolos
  gerados do catálogo (`UIColor.accentSoft`, `.background`…), nunca hex nem `UIColor(named:)`.
- `App/AppComposer` é a raiz de composição: monta as abas e, nos próximos passos,
  injeta as dependências. As telas nunca criam as próprias dependências.
- Valores digitados com `.numberPad` (ADR 0005); validação no view model.

## Arquitetura
- **UIKit em código**, sem storyboard. Auto Layout programático.
- **MVVM**: view controllers finos; view models `@MainActor` com `@Published`; ligação via Combine.
- **Camadas**: Apresentação → View models → Serviços → Infraestrutura. Cada camada conhece a
  de baixo só por protocolos.
- **Injeção de dependência**: só a composição em `App/` decide implementações (mock ou HTTP,
  memória ou Secure Enclave).
- **Concorrência**: estado compartilhado em `actor` (ex.: `TransactionTracker`); UI só na main thread.

## Componentes previstos
- `NodeClient` (protocolo) com `MockNodeClient` (latência e falhas configuráveis) e `HTTPNodeClient`.
- `TransactionSigner` com `InMemorySigner` (testes e quando não há Secure Enclave) e
  `SecureEnclaveSigner` (quando `SecureEnclave.isAvailable`; ADRs 0006 e 0007:
  `.userPresence`, `WhenUnlockedThisDeviceOnly`, uma carteira por aparelho, sem backup).
- `NodePool` (`Services/`, um `actor` que também é `NodeClient`):
  - health check de todos em paralelo (`refresh`, ou `monitor(every:)` em laço);
  - **altura de referência** = a (f+1)-ésima maior altura informada (f = 1): pelo menos um nó
    honesto chegou lá, então um nó mentindo a altura sozinho não muda a referência;
  - escolhe o mais rápido entre os que estão na referência e **fica com ele** enquanto
    continuar em dia (menos trocas, menos chance de o saldo "voltar no tempo");
  - failover em `.unreachable`, `.timedOut`, `.invalidResponse` e `SYNCING`: tenta os em dia,
    depois os atrasados, depois os fora do ar. Outras recusas (`INVALID_NONCE`…) não trocam de nó;
  - se algum nó pode ter recebido o pedido, o erro final é de resultado desconhecido.
- `TransactionTracker` (máquina de estados da transação, persistência em disco, write-ahead).
- Saldo disponível = saldo confirmado − saídas pendentes. Depósitos pendentes não contam.
- A Carteira se atualiza sozinha a cada 5 s enquanto está visível (`keepUpdated`, polling:
  o contrato não tem push). Começa em `viewWillAppear`, é cancelada em `viewDidDisappear`.

## Demonstração ou rede de verdade (`App/NodeSource`)
- Sem a variável de ambiente `COINCOIN_NODES`, o app abre a demonstração (`DemoEnvironment`).
- Com ela (URLs separadas por vírgula), usa `NodePool` + `HTTPNodeClient` e inicia o health
  check a cada 5 s. Entradas inválidas são ignoradas; nenhuma válida = app sem nós ("sem
  conexão"), nunca a demonstração sem avisar.
- No Xcode: Product › Scheme › Edit Scheme › Run › Arguments › Environment Variables
  (`COINCOIN_NODES` = `http://127.0.0.1:8081,http://127.0.0.1:8082,http://127.0.0.1:8083,http://127.0.0.1:8084`).
  É configuração da máquina (na fase 10, IPs da LAN), por isso fica no esquema pessoal.
- Pelo terminal: `SIMCTL_CHILD_COINCOIN_NODES=… xcrun simctl launch booted personalproject.Coincoin`.
- Para ter saldo: copie o endereço em Receber e, em `node/`, rode
  `go run ./cmd/coincoin-tx -to <endereço> -amount 500`.

## Estrutura de pastas (alvo)
Projeto Xcode em `app/Coincoin.xcodeproj`; código do app em `app/Coincoin/`:
```
App/  Features/{Onboarding,Wallet,Activity}/  Services/
Infrastructure/{API,Crypto,Storage}/
```
Testes em `app/CoincoinTests/` (Swift Testing) e `app/CoincoinUITests/` (XCTest).

## Convenções
- Códigos de erro da API são tratados pelo `code`, nunca pelo texto da mensagem.
- Toda chamada de rede tem timeout explícito (`HTTPNodeClient`: 5 s por padrão, total do pedido).
- `HTTPNodeClient` separa o que certamente não chegou ao nó (`.unreachable`: conexão recusada,
  host desconhecido) do que pode ter chegado (`.timedOut`, `.invalidResponse`: prazo, conexão
  caída, 5xx, resposta fora do contrato). Só o primeiro permite concluir "não foi enviado".
- Respostas 2xx também são conferidas: hash, endereço e cursor precisam bater com o pedido.
- Testes de view model usam o mock com falhas e latência.
- Rodar os testes antes de considerar uma tarefa concluída.
