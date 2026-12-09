import Foundation
import Synchronization
import Testing
@testable import Coincoin

/// Responde pedidos HTTP sem rede. Cada teste registra um host próprio, então os testes
/// podem rodar em paralelo sem um ver as respostas do outro.
nonisolated final class StubURLProtocol: URLProtocol, @unchecked Sendable {
    enum Reply: Sendable {
        case http(status: Int, body: String)
        case failure(URLError.Code)
    }

    struct Seen: Sendable {
        let method: String
        let url: URL
        let body: Data
        let contentType: String?
    }

    private struct Route {
        var reply: Reply
        var seen: [Seen] = []
    }

    private static let routes = Mutex<[String: Route]>([:])

    static func node(replying reply: Reply) -> (client: HTTPNodeClient, seen: () -> [Seen]) {
        let host = "n\(UUID().uuidString.prefix(8).lowercased()).test"
        routes.withLock { $0[host] = Route(reply: reply) }
        let client = HTTPNodeClient(baseURL: URL(string: "http://\(host):8081")!, protocolClasses: [StubURLProtocol.self])
        return (client, { routes.withLock { $0[host]?.seen ?? [] } })
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url, let host = url.host() else {
            client?.urlProtocol(self, didFailWithError: URLError(.badURL))
            return
        }
        let seen = Seen(
            method: request.httpMethod ?? "GET", url: url, body: Self.body(of: request),
            contentType: request.value(forHTTPHeaderField: "Content-Type"))
        let reply = Self.routes.withLock { routes -> Reply? in
            routes[host]?.seen.append(seen)
            return routes[host]?.reply
        }

        switch reply {
        case .http(let status, let body)?:
            let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: Data(body.utf8))
            client?.urlProtocolDidFinishLoading(self)
        case .failure(let code)?:
            client?.urlProtocol(self, didFailWithError: URLError(code))
        case nil:
            client?.urlProtocol(self, didFailWithError: URLError(.cannotFindHost))
        }
    }

    private static func body(of request: URLRequest) -> Data {
        if let body = request.httpBody {
            return body
        }
        guard let stream = request.httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while stream.hasBytesAvailable {
            let count = stream.read(&buffer, maxLength: buffer.count)
            guard count > 0 else { break }
            data.append(buffer, count: count)
        }
        return data
    }
}

struct HTTPNodeClientTests {
    static let alice = Address(hex: String(repeating: "a1", count: 20))!
    static let bob = Address(hex: String(repeating: "b0", count: 20))!
    static let envelope = TransactionEnvelope(
        payload: Data(#"{"amount":10,"nonce":0,"to":"\#(bob.hex)","type":"transfer"}"#.utf8),
        signature: Data([0x30, 0x45]), publicKey: Data([0x30, 0x59]))

    static func statusJSON(_ hash: TxHash, _ status: String = "pending", height: String = "null") -> String {
        #"{"hash":"\#(hash.hex)","status":"\#(status)","height":\#(height),"failureCode":null}"#
    }

    @Test func contaUsaACaminhoDoContratoEDecodificaARespostaDoNo() async throws {
        let (client, seen) = StubURLProtocol.node(replying: .http(status: 200, body:
            #"{"address":"\#(Self.alice.hex)","balance":1250,"nextNonce":5,"height":1482}"#))

        let account = try await client.account(Self.alice)

        #expect(account.balance == Amount(1250) && account.nextNonce == 5 && account.height == 1482)
        #expect(seen().first?.method == "GET")
        #expect(seen().first?.url.path() == "/accounts/\(Self.alice.hex)")
    }

    @Test func historicoMandaLimitEBeforeSoQuandoExiste() async throws {
        let (client, seen) = StubURLProtocol.node(replying: .http(status: 200, body: #"{"items":[],"nextBefore":null}"#))

        _ = try await client.transactions(of: Self.alice, before: nil, limit: 50)
        _ = try await client.transactions(of: Self.alice, before: 1402, limit: 20)

        let queries = seen().map { $0.url.query() }
        #expect(queries == ["limit=50", "limit=20&before=1402"])
        #expect(seen().first?.url.path() == "/accounts/\(Self.alice.hex)/txs")
    }

    @Test func envioMandaOsBytesDoEnvelopeEmPOST() async throws {
        let (client, seen) = StubURLProtocol.node(replying: .http(status: 202, body: Self.statusJSON(Self.envelope.hash)))

        let status = try await client.submit(Self.envelope)

        #expect(status.state == .pending)
        let request = try #require(seen().first)
        #expect(request.method == "POST" && request.url.path() == "/tx")
        #expect(request.contentType == "application/json")
        #expect(request.body == (try APICoding.makeEncoder().encode(Self.envelope)))
    }

    @Test func reenvioDeTransacaoConfirmadaVoltaComAAltura() async throws {
        let (client, _) = StubURLProtocol.node(replying: .http(status: 200, body: Self.statusJSON(Self.envelope.hash, "confirmed", height: "7")))

        #expect(try await client.submit(Self.envelope).state == .confirmed(height: 7))
    }

    @Test(arguments: [
        (409, "INVALID_NONCE", APIErrorCode.invalidNonce),
        (422, "INSUFFICIENT_FUNDS", APIErrorCode.insufficientFunds),
        (404, "TX_NOT_FOUND", APIErrorCode.txNotFound),
        (503, "SYNCING", APIErrorCode.syncing),
        (418, "CODIGO_NOVO", APIErrorCode(rawValue: "CODIGO_NOVO")),
    ])
    func recusaDoNoViraRejectedComOCodigo(status: Int, code: String, expected: APIErrorCode) async {
        let (client, _) = StubURLProtocol.node(replying: .http(status: status, body: #"{"error":{"code":"\#(code)","message":"x"}}"#))

        await #expect(throws: NodeClientError.rejected(APIError(code: expected, message: "x"))) {
            try await client.submit(Self.envelope)
        }
    }

    @Test(arguments: [
        (500, #"{"error":{"code":"INTERNAL","message":"erro interno"}}"#),
        (502, "<html>bad gateway</html>"),
        (404, "não é json"),
        (200, "{}"),
        (200, #"{"hash":"\#(String(repeating: "f", count: 64))","status":"pending","height":null,"failureCode":null}"#),
    ])
    func respostaForaDoContratoEInvalidaEOResultadoFicaDesconhecido(status: Int, body: String) async {
        let (client, _) = StubURLProtocol.node(replying: .http(status: status, body: body))

        await #expect(throws: NodeClientError.invalidResponse) {
            try await client.submit(Self.envelope)
        }
        #expect(NodeClientError.invalidResponse.outcomeIsUnknown)
    }

    @Test func contaDeOutroEnderecoEInvalida() async {
        let (client, _) = StubURLProtocol.node(replying: .http(status: 200, body:
            #"{"address":"\#(Self.bob.hex)","balance":1,"nextNonce":0,"height":1}"#))

        await #expect(throws: NodeClientError.invalidResponse) {
            try await client.account(Self.alice)
        }
    }

    @Test func historicoComItemAlheioOuForaDoCursorEInvalido() async {
        let other = Address(hex: String(repeating: "cc", count: 20))!
        let item = { (from: Address, height: Int) in
            #"{"hash":"\#(String(repeating: "e", count: 64))","from":"\#(from.hex)","to":"\#(Self.bob.hex)","amount":1,"nonce":0,"status":"confirmed","height":\#(height),"failureCode":null,"timestamp":1794700000}"#
        }
        let alheio = StubURLProtocol.node(replying: .http(status: 200, body: #"{"items":[\#(item(other, 3))],"nextBefore":null}"#)).client
        let foraDoCursor = StubURLProtocol.node(replying: .http(status: 200, body: #"{"items":[\#(item(Self.alice, 9))],"nextBefore":null}"#)).client

        await #expect(throws: NodeClientError.invalidResponse) {
            try await alheio.transactions(of: Self.alice, before: nil, limit: 50)
        }
        await #expect(throws: NodeClientError.invalidResponse) {
            try await foraDoCursor.transactions(of: Self.alice, before: 5, limit: 50)
        }
    }

    @Test(arguments: [
        (URLError.Code.cannotConnectToHost, NodeClientError.unreachable),
        (.cannotFindHost, .unreachable),
        (.notConnectedToInternet, .unreachable),
        (.timedOut, .timedOut),
        (.networkConnectionLost, .timedOut),
        (.cancelled, .cancelled),
    ])
    func falhaDeTransporteSeparaONaoChegouDoTalvezTenhaChegado(code: URLError.Code, expected: NodeClientError) async {
        let (client, _) = StubURLProtocol.node(replying: .failure(code))

        await #expect(throws: expected) {
            try await client.submit(Self.envelope)
        }
        #expect(expected.outcomeIsUnknown == (expected != .unreachable))
    }

    @Test func portaFechadaDeVerdadeEUnreachable() async {
        let client = HTTPNodeClient(baseURL: URL(string: "http://127.0.0.1:1")!, timeout: .seconds(2))

        await #expect(throws: NodeClientError.unreachable) {
            try await client.health()
        }
    }

    @Test func saudeDecodificaOFormatoDoNo() async throws {
        let (client, seen) = StubURLProtocol.node(replying: .http(status: 200, body: #"{"nodeId":"n3","status":"ok","height":12}"#))

        let health = try await client.health()

        #expect(health.nodeId == "n3" && health.status == .ok && health.height == 12)
        #expect(seen().first?.url.path() == "/health")
    }
}
