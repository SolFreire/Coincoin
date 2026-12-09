import Foundation
import Testing
@testable import Coincoin

/// Nó falso: altura e atraso do health check configuráveis, e uma falha opcional para as
/// demais chamadas. Guarda o que recebeu.
actor ScriptedNode: NodeClient {
    let name: String
    private var height: UInt64?
    private var status: HealthResponse.Status = .ok
    private var delay: Duration
    private var failure: NodeClientError?
    private(set) var submitted: [TxHash] = []
    private(set) var reads = 0

    init(_ name: String, height: UInt64?, delay: Duration = .zero, failure: NodeClientError? = nil) {
        self.name = name
        self.height = height
        self.delay = delay
        self.failure = failure
    }

    func set(delay: Duration) { self.delay = delay }
    func set(failure: NodeClientError?) { self.failure = failure }

    private func check() throws(NodeClientError) {
        if height == nil { throw .unreachable }
        if let failure { throw failure }
    }

    func health() async throws(NodeClientError) -> HealthResponse {
        if delay > .zero {
            try? await Task.sleep(for: delay)
        }
        guard let height else { throw .unreachable }
        return HealthResponse(nodeId: name, status: status, height: height)
    }

    func account(_ address: Address) async throws(NodeClientError) -> AccountResponse {
        reads += 1
        try check()
        return AccountResponse(address: address, balance: Amount(0), nextNonce: 0, height: height ?? 0)
    }

    func transactions(of address: Address, before: UInt64?, limit: Int) async throws(NodeClientError) -> TxListResponse {
        reads += 1
        try check()
        return TxListResponse(items: [], nextBefore: nil)
    }

    func status(of hash: TxHash) async throws(NodeClientError) -> TxStatusResponse {
        reads += 1
        try check()
        return TxStatusResponse(hash: hash, state: .pending)
    }

    func submit(_ envelope: TransactionEnvelope) async throws(NodeClientError) -> TxStatusResponse {
        submitted.append(envelope.hash)
        try check()
        return TxStatusResponse(hash: envelope.hash, state: .pending)
    }
}

struct NodePoolTests {
    static let alice = Address(hex: String(repeating: "a1", count: 20))!
    static let envelope = TransactionEnvelope(payload: Data("{}".utf8), signature: Data([1]), publicKey: Data([2]))
    static let slow = Duration.milliseconds(80)

    static func pool(_ nodes: ScriptedNode...) -> NodePool {
        NodePool(members: nodes.map { NodePool.Member(name: $0.name, client: $0) })
    }

    static func rejected(_ code: APIErrorCode) -> NodeClientError {
        .rejected(APIError(code: code, message: "x"))
    }

    @Test func escolheOMaisRapidoEntreOsQueEstaoEmDia() async {
        let pool = Self.pool(
            ScriptedNode("n1", height: 10, delay: Self.slow),
            ScriptedNode("n2", height: 10),
            ScriptedNode("n3", height: 7))

        await pool.refresh()

        #expect(await pool.referenceHeight == 10)
        #expect(await pool.current == "n2")
    }

    @Test func umNoMentindoAAlturaNaoDefineAReferencia() async {
        let pool = Self.pool(
            ScriptedNode("mentiroso", height: 1_000_000, delay: Self.slow),
            ScriptedNode("n2", height: 10),
            ScriptedNode("n3", height: 10),
            ScriptedNode("n4", height: 9))

        await pool.refresh()

        let chosen = await pool.current
        #expect(await pool.referenceHeight == 10)
        #expect(chosen == "n2" || chosen == "n3")
    }

    @Test func noAtualFicaEnquantoContinuaEmDia() async {
        let n1 = ScriptedNode("n1", height: 10)
        let n2 = ScriptedNode("n2", height: 10, delay: Self.slow)
        let pool = Self.pool(n1, n2)
        await pool.refresh()
        #expect(await pool.current == "n1")

        await n1.set(delay: Self.slow)
        await n2.set(delay: .zero)
        await pool.refresh()

        #expect(await pool.current == "n1")
    }

    @Test func falhaSemRespostaReenviaOMesmoEnvelopeAOutroNo() async throws {
        let n1 = ScriptedNode("n1", height: 10, failure: .timedOut)
        let n2 = ScriptedNode("n2", height: 10, delay: Self.slow)
        let pool = Self.pool(n1, n2)
        await pool.refresh()

        let status = try await pool.submit(Self.envelope)

        #expect(status.hash == Self.envelope.hash)
        #expect(await n1.submitted == [Self.envelope.hash])
        #expect(await n2.submitted == [Self.envelope.hash])
        #expect(await pool.current == "n2")
        #expect(await pool.condition(of: "n1") == .down)
    }

    @Test func recusaDoNoNaoTrocaDeNo() async {
        let n1 = ScriptedNode("n1", height: 10, failure: Self.rejected(.invalidNonce))
        let n2 = ScriptedNode("n2", height: 10, delay: Self.slow)
        let pool = Self.pool(n1, n2)
        await pool.refresh()

        await #expect(throws: Self.rejected(.invalidNonce)) {
            try await pool.submit(Self.envelope)
        }
        #expect(await n2.submitted.isEmpty)
        #expect(await pool.current == "n1")
    }

    @Test func noSincronizandoPassaAVezAoProximo() async throws {
        let n1 = ScriptedNode("n1", height: 10, failure: Self.rejected(.syncing))
        let n2 = ScriptedNode("n2", height: 10, delay: Self.slow)
        let pool = Self.pool(n1, n2)
        await pool.refresh()

        _ = try await pool.account(Self.alice)

        #expect(await pool.current == "n2")
        #expect(await pool.condition(of: "n1") == .syncing)
    }

    @Test func noAtrasadoSoEUsadoQuandoOsEmDiaFalham() async throws {
        let n1 = ScriptedNode("n1", height: 10, failure: .unreachable)
        let n2 = ScriptedNode("n2", height: 10, failure: .unreachable)
        let behind = ScriptedNode("atrasado", height: 4)
        let pool = Self.pool(behind, n1, n2)
        await pool.refresh()
        #expect(await pool.current != "atrasado")

        let account = try await pool.account(Self.alice)

        #expect(account.height == 4)
        #expect(await pool.current == "atrasado")
    }

    @Test func seAlgumNoPodeTerRecebidoOResultadoEDesconhecido() async {
        let pool = Self.pool(
            ScriptedNode("n1", height: 10, failure: .unreachable),
            ScriptedNode("n2", height: 10, delay: Self.slow, failure: .timedOut),
            ScriptedNode("n3", height: nil))
        await pool.refresh()

        await #expect(throws: NodeClientError.timedOut) {
            try await pool.submit(Self.envelope)
        }
    }

    @Test func todosInalcancaveisESemNosDaoUnreachable() async {
        let down = Self.pool(ScriptedNode("n1", height: nil), ScriptedNode("n2", height: nil))
        let empty = NodePool(members: [])

        await #expect(throws: NodeClientError.unreachable) {
            try await down.account(Self.alice)
        }
        await #expect(throws: NodeClientError.unreachable) {
            try await empty.account(Self.alice)
        }
    }

    @Test func primeiraChamadaFazOHealthCheckSozinha() async throws {
        let n1 = ScriptedNode("n1", height: 3)
        let pool = Self.pool(n1)

        _ = try await pool.status(of: Self.envelope.hash)

        #expect(await pool.current == "n1")
        #expect(await n1.reads == 1)
    }
}
