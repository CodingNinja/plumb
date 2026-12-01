import Foundation

/// Where the daemon listens. Only the local door exists in v1.0; the LAN door (TLS with a client identity) adds
/// a case here and a stream in `PlumbClient.openStream`.
public enum PlumbEndpoint: Equatable, Sendable {
    /// `unix:<data>/run/plumb.sock` (AM1 5.1).
    case unix(path: String)
}

/// Everything a `PlumbClient` needs to open sessions.
public struct PlumbClientConfiguration: Sendable {
    public var endpoint: PlumbEndpoint
    public var client: ClientInfo
    public var auth: HelloAuth
    /// The actions this client can perform (AM1 5.3, seam 48).
    public var capabilities: [ClientCapability]
    /// Optional protocol features to ask for in `want.features`.
    public var features: [String]
    public var reconnect: ReconnectPolicy
    /// How often the client pings; two missed pongs drop the connection (AM1 5.3).
    public var heartbeatInterval: Duration
    /// How long opening the socket may take, and, separately, how long the WebSocket handshake and `session.hello`
    /// together may take. An attempt that exceeds either fails and goes through back-off.
    public var connectTimeout: Duration

    public init(
        endpoint: PlumbEndpoint,
        client: ClientInfo,
        auth: HelloAuth = HelloAuth(kind: .peer),
        capabilities: [ClientCapability] = [],
        features: [String] = [],
        reconnect: ReconnectPolicy = ReconnectPolicy(),
        heartbeatInterval: Duration = PlumbProtocol.heartbeatInterval,
        connectTimeout: Duration = .seconds(5)
    ) {
        self.endpoint = endpoint
        self.client = client
        self.auth = auth
        self.capabilities = capabilities
        self.features = features
        self.reconnect = reconnect
        self.heartbeatInterval = heartbeatInterval
        self.connectTimeout = connectTimeout
    }
}

/// Where the client is in its connect / reconnect cycle.
public enum PlumbConnectionState: Equatable, Sendable {
    /// Not started yet.
    case idle
    /// Opening connection attempt `attempt` (1-based, counted since the last session ended).
    case connecting(attempt: Int)
    /// A session is open.
    case connected(SessionWelcome)
    /// Waiting `delay` before the next attempt.
    case waitingToReconnect(attempt: Int, delay: Duration, lastError: String)
    /// Stopped for good.
    case stopped(PlumbStopReason)
}

/// What a subscription sequence yields (AM1 5.5).
public enum PlumbSubscriptionUpdate: Equatable, Sendable {
    /// The full current state: first, and again after every refetch (a reset, a gap in `seq`, a reconnect whose
    /// cursor the daemon no longer holds). Replace the model with it.
    case snapshot(SubscribeResult)
    /// One delta, in `seq` order with no gaps.
    case event(SubEventParams)
    /// The daemon reset the subscription; a `.snapshot` follows once the client has resubscribed.
    case reset(SubResetReason)
}

/// A live subscription. It ends when the consumer stops iterating (the client unsubscribes), when the client
/// stops, or with an error when the daemon refuses the subscription.
public typealias PlumbSubscription = AsyncThrowingStream<PlumbSubscriptionUpdate, any Error>
