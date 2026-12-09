import Foundation

/// Vários nós vistos como um só `NodeClient`: mede a saúde de cada um, escolhe com quem falar
/// e troca de nó quando ele falha.
actor NodePool: NodeClient {
    nonisolated struct Member: Sendable {
        let name: String
        let client: any NodeClient
    }

    nonisolated enum Condition: Equatable, Sendable {
        case unknown
        case down
        case syncing
        case up(height: UInt64, latency: Duration)
    }

    private let members: [Member]
    private let faultTolerance: Int
    private var conditions: [String: Condition]
    private(set) var current: String?
    private(set) var referenceHeight: UInt64 = 0

    init(members: [Member], faultTolerance: Int = 1) {
        self.members = members
        self.faultTolerance = faultTolerance
        self.conditions = Dictionary(uniqueKeysWithValues: members.map { ($0.name, .unknown) })
    }

    func condition(of name: String) -> Condition {
        conditions[name] ?? .unknown
    }

    func refresh() async {
        let clock = ContinuousClock()
        let results = await withTaskGroup(of: (String, Condition).self) { group in
            for member in members {
                group.addTask {
                    let start = clock.now
                    guard let health = try? await member.client.health() else { return (member.name, .down) }
                    let latency = clock.now - start
                    return (member.name, health.status == .ok ? .up(height: health.height, latency: latency) : .syncing)
                }
            }
            return await group.reduce(into: [String: Condition]()) { $0[$1.0] = $1.1 }
        }
        conditions = results

        let heights = results.values.compactMap { condition -> UInt64? in
            if case .up(let height, _) = condition { height } else { nil }
        }.sorted(by: >)
        if !heights.isEmpty {
            referenceHeight = heights[min(faultTolerance, heights.count - 1)]
        }
        if let current, isEligible(current) {
            return
        }
        current = ranked().first.flatMap { isEligible($0.name) ? $0.name : nil }
    }

    func monitor(every interval: Duration) async {
        while !Task.isCancelled {
            await refresh()
            try? await Task.sleep(for: interval)
        }
    }

    func health() async throws(NodeClientError) -> HealthResponse {
        try await perform { client async throws(NodeClientError) in try await client.health() }
    }

    func account(_ address: Address) async throws(NodeClientError) -> AccountResponse {
        try await perform { client async throws(NodeClientError) in try await client.account(address) }
    }

    func transactions(of address: Address, before: UInt64?, limit: Int) async throws(NodeClientError) -> TxListResponse {
        try await perform { client async throws(NodeClientError) in
            try await client.transactions(of: address, before: before, limit: limit)
        }
    }

    func status(of hash: TxHash) async throws(NodeClientError) -> TxStatusResponse {
        try await perform { client async throws(NodeClientError) in try await client.status(of: hash) }
    }

    func submit(_ envelope: TransactionEnvelope) async throws(NodeClientError) -> TxStatusResponse {
        try await perform { client async throws(NodeClientError) in try await client.submit(envelope) }
    }

    /// Tenta o nó atual e, se ele falhar sem responder, os outros em ordem de preferência.
    /// Reenviar a mesma chamada a outro nó é seguro: leituras não mudam nada, e o mesmo
    /// envelope tem o mesmo hash em qualquer nó (idempotência).
    private func perform<Response>(
        _ call: (any NodeClient) async throws(NodeClientError) -> Response
    ) async throws(NodeClientError) -> Response {
        if current == nil {
            await refresh()
        }
        var failures: [NodeClientError] = []
        for member in ranked() {
            do {
                let response = try await call(member.client)
                current = member.name
                return response
            } catch {
                switch error {
                case .cancelled:
                    throw error
                case .rejected(let apiError) where apiError.code != .syncing:
                    throw error
                default:
                    failures.append(error)
                    if case .rejected = error {
                        conditions[member.name] = .syncing
                    } else {
                        conditions[member.name] = .down
                    }
                    if current == member.name {
                        current = nil
                    }
                }
            }
        }
        throw Self.combined(failures)
    }

    /// Se algum nó pode ter recebido o pedido, o resultado do conjunto é desconhecido.
    static func combined(_ failures: [NodeClientError]) -> NodeClientError {
        failures.first(where: \.outcomeIsUnknown) ?? failures.first ?? .unreachable
    }

    private func isEligible(_ name: String) -> Bool {
        guard case .up(let height, _) = conditions[name] else { return false }
        return height >= referenceHeight
    }

    /// Ordem de tentativa: o atual; os em dia, do mais rápido ao mais lento; os atrasados, do
    /// mais alto ao mais baixo; por fim os que estão fora ou sem notícia (podem ter voltado).
    private func ranked() -> [Member] {
        func rank(_ member: Member) -> (Int, UInt64, Duration) {
            if member.name == current, isEligible(member.name) {
                return (0, 0, .zero)
            }
            switch conditions[member.name] ?? .unknown {
            case .up(let height, let latency) where height >= referenceHeight:
                return (1, 0, latency)
            case .up(let height, _):
                return (2, UInt64.max - height, .zero)
            case .syncing:
                return (3, 0, .zero)
            case .unknown, .down:
                return (4, 0, .zero)
            }
        }
        return members.sorted { rank($0) < rank($1) }
    }
}
