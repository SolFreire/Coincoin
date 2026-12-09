import Foundation

/// Fala com um nó pela API HTTP de `api/contrato.md`.
nonisolated struct HTTPNodeClient: NodeClient {
    static let maxBodySize = 1 << 20

    let baseURL: URL
    private let session: URLSession

    init(baseURL: URL, timeout: Duration = .seconds(5), protocolClasses: [AnyClass] = []) {
        let seconds = Double(timeout.components.seconds) + Double(timeout.components.attoseconds) / 1e18
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = seconds
        configuration.timeoutIntervalForResource = seconds
        configuration.waitsForConnectivity = false
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.urlCache = nil
        if !protocolClasses.isEmpty {
            configuration.protocolClasses = protocolClasses
        }
        self.baseURL = baseURL
        self.session = URLSession(configuration: configuration)
    }

    func health() async throws(NodeClientError) -> HealthResponse {
        try await get(["health"])
    }

    func account(_ address: Address) async throws(NodeClientError) -> AccountResponse {
        let response: AccountResponse = try await get(["accounts", address.hex])
        guard response.address == address else { throw .invalidResponse }
        return response
    }

    func transactions(of address: Address, before: UInt64?, limit: Int) async throws(NodeClientError) -> TxListResponse {
        var query = [URLQueryItem(name: "limit", value: String(limit))]
        if let before {
            query.append(URLQueryItem(name: "before", value: String(before)))
        }
        let response: TxListResponse = try await get(["accounts", address.hex, "txs"], query: query)
        let followsContract = response.items.allSatisfy { item in
            guard item.from == address || item.to == address, case .confirmed(let height) = item.state else {
                return false
            }
            return before.map { height < $0 } ?? true
        }
        guard followsContract else { throw .invalidResponse }
        return response
    }

    func status(of hash: TxHash) async throws(NodeClientError) -> TxStatusResponse {
        let response: TxStatusResponse = try await get(["tx", hash.hex])
        guard response.hash == hash else { throw .invalidResponse }
        return response
    }

    func submit(_ envelope: TransactionEnvelope) async throws(NodeClientError) -> TxStatusResponse {
        guard let body = try? APICoding.makeEncoder().encode(envelope) else { throw .invalidResponse }
        var request = URLRequest(url: url(["tx"]))
        request.httpMethod = "POST"
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        let response: TxStatusResponse = try await send(request)
        guard response.hash == envelope.hash else { throw .invalidResponse }
        return response
    }

    private func get<Response: Decodable>(_ path: [String], query: [URLQueryItem] = []) async throws(NodeClientError) -> Response {
        try await send(URLRequest(url: url(path, query: query)))
    }

    private func url(_ path: [String], query: [URLQueryItem] = []) -> URL {
        var url = path.reduce(baseURL) { $0.appending(path: $1) }
        if !query.isEmpty {
            url.append(queryItems: query)
        }
        return url
    }

    private func send<Response: Decodable>(_ request: URLRequest) async throws(NodeClientError) -> Response {
        var request = request
        request.setValue("application/json", forHTTPHeaderField: "Accept")

        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: request)
        } catch {
            throw Self.classify(error)
        }
        guard let http = response as? HTTPURLResponse, data.count <= Self.maxBodySize else {
            throw .invalidResponse
        }

        let decoder = APICoding.makeDecoder()
        switch http.statusCode {
        case 200..<300:
            guard let value = try? decoder.decode(Response.self, from: data) else { throw .invalidResponse }
            return value
        case 400..<500:
            guard let apiError = try? decoder.decode(APIError.self, from: data) else { throw .invalidResponse }
            throw .rejected(apiError)
        default:
            if let apiError = try? decoder.decode(APIError.self, from: data), apiError.code == .syncing {
                throw .rejected(apiError)
            }
            throw .invalidResponse
        }
    }

    /// Separa o que certamente não chegou ao nó (`unreachable`) do que pode ter chegado.
    static func classify(_ error: any Error) -> NodeClientError {
        if error is CancellationError {
            return .cancelled
        }
        guard let urlError = error as? URLError else {
            return .timedOut
        }
        switch urlError.code {
        case .cancelled:
            return .cancelled
        case .cannotConnectToHost, .cannotFindHost, .dnsLookupFailed, .notConnectedToInternet,
             .badURL, .unsupportedURL, .appTransportSecurityRequiresSecureConnection:
            return .unreachable
        default:
            return .timedOut
        }
    }
}
