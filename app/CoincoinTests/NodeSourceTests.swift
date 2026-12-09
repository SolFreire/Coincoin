import Foundation
import Testing
@testable import Coincoin

struct NodeSourceTests {
    @Test func semAVariavelAbreADemonstracao() {
        #expect(NodeSource.from(environment: [:]) == .demo)
    }

    @Test func listaDeNosViraRede() {
        let source = NodeSource.from(environment: [
            "COINCOIN_NODES": "http://127.0.0.1:8081, http://127.0.0.1:8082,http://127.0.0.1:8081",
        ])

        #expect(source == .network([URL(string: "http://127.0.0.1:8081")!, URL(string: "http://127.0.0.1:8082")!]))
    }

    @Test func entradasInvalidasSaoIgnoradasSemCairNaDemonstracao() {
        let source = NodeSource.from(environment: [
            "COINCOIN_NODES": "ftp://x:1,127.0.0.1:8081,http://,http://a:1/?x=1,https://no.local:8443",
        ])
        let nada = NodeSource.from(environment: ["COINCOIN_NODES": "lixo"])

        #expect(source == .network([URL(string: "https://no.local:8443")!]))
        #expect(nada == .network([]))
    }

    @Test func nomeDoNoEHostEPorta() {
        #expect(NodeSource.name(of: URL(string: "http://127.0.0.1:8083")!) == "127.0.0.1:8083")
        #expect(NodeSource.name(of: URL(string: "https://no.local")!) == "no.local")
    }

    @Test @MainActor func redeSemNosRespondeSemConexao() async {
        let node = AppComposer(source: .network([])).makeNode(wallet: Address(hex: String(repeating: "a1", count: 20))!)

        #expect(node is NodePool)
        await #expect(throws: NodeClientError.unreachable) {
            try await node.health()
        }
    }
}
