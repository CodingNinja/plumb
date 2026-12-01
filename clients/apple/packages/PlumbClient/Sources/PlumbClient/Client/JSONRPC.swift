import Foundation

/// JSON-RPC 2.0 envelopes for plumb.v1 (AM1 5.2, 5.4). Request ids are non-empty strings.
enum JSONRPC {
    struct Request<Params: Encodable>: Encodable {
        let jsonrpc = "2.0"
        let id: String
        let method: String
        let params: Params
    }

    struct Notification<Params: Encodable>: Encodable {
        let jsonrpc = "2.0"
        let method: String
        let params: Params
    }

    /// The members every incoming message is classified by.
    private struct Head: Decodable {
        let jsonrpc: String
        let id: String?
        let method: String?
        let error: RPCError?
        let hasResult: Bool

        enum CodingKeys: String, CodingKey { case jsonrpc, id, method, error, result }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            jsonrpc = try container.decode(String.self, forKey: .jsonrpc)
            id = try container.decodeIfPresent(String.self, forKey: .id)
            method = try container.decodeIfPresent(String.self, forKey: .method)
            error = try container.decodeIfPresent(RPCError.self, forKey: .error)
            hasResult = container.contains(.result)
        }
    }

    struct ResultBox<Result: Decodable>: Decodable {
        let result: Result
    }

    /// One message from the daemon.
    enum Incoming {
        /// A response: the whole frame, so the waiting caller decodes `result` as its own type.
        case result(id: String, frame: Data)
        case error(id: String, RPCError)
        /// A notification with its params re-serialised (an absent params is `{}`).
        case notification(method: String, params: Data)
        /// A request from the daemon. plumb.v1.0 defines none for this client.
        case request(id: String, method: String)
    }

    static func parse(_ text: String, using decoder: JSONDecoder) throws -> Incoming {
        let frame = Data(text.utf8)
        let head: Head
        do {
            head = try decoder.decode(Head.self, from: frame)
        } catch {
            throw PlumbClientError.protocolViolation("not a JSON-RPC message: \(error)")
        }
        guard head.jsonrpc == "2.0" else { throw PlumbClientError.protocolViolation("jsonrpc is not 2.0") }
        switch (head.id, head.method) {
        case let (id?, method?):
            return .request(id: id, method: method)
        case let (nil, method?):
            return try .notification(method: method, params: params(of: frame))
        case let (id?, nil):
            if let error = head.error {
                return .error(id: id, error)
            }
            guard head.hasResult else { throw PlumbClientError.protocolViolation("response \(id) has neither result nor error") }
            return .result(id: id, frame: frame)
        case (nil, nil):
            throw PlumbClientError.protocolViolation("message has neither id nor method")
        }
    }

    private static func params(of frame: Data) throws -> Data {
        guard let object = try JSONSerialization.jsonObject(with: frame) as? [String: Any] else {
            throw PlumbClientError.protocolViolation("message is not an object")
        }
        guard let params = object["params"] else { return Data("{}".utf8) }
        return try JSONSerialization.data(withJSONObject: params)
    }
}
