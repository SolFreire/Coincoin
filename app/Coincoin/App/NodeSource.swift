import Foundation

/// De onde vêm as respostas do nó: a demonstração em memória ou uma rede de verdade.
nonisolated enum NodeSource: Equatable, Sendable {
    static let environmentKey = "COINCOIN_NODES"

    case demo
    case network([URL])

    /// `COINCOIN_NODES=http://127.0.0.1:8081,http://127.0.0.1:8082` liga o app aos nós.
    /// Sem a variável, o app abre a demonstração. Entradas inválidas são ignoradas; se nenhuma
    /// for válida, o app fica sem nós (e mostra "sem conexão") em vez de cair na demonstração
    /// sem avisar.
    static func from(environment: [String: String]) -> NodeSource {
        guard let text = environment[environmentKey] else { return .demo }
        var urls: [URL] = []
        for entry in text.split(separator: ",") {
            let trimmed = entry.trimmingCharacters(in: .whitespaces)
            guard let url = URL(string: trimmed), ["http", "https"].contains(url.scheme),
                  url.host() != nil, url.query() == nil, !urls.contains(url) else { continue }
            urls.append(url)
        }
        return .network(urls)
    }

    static func name(of url: URL) -> String {
        url.port.map { "\(url.host() ?? ""):\($0)" } ?? url.host() ?? url.absoluteString
    }
}
