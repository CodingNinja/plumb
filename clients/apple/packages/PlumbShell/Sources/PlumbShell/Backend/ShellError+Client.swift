import PlumbClient

extension ShellError {
    /// What the shell shows for anything a `PlumbClient` call can throw. The daemon's answer keeps its
    /// `plumb_code` and `message_key`; transport failures get the client keys; the daemon's English message never
    /// leaves this function (APP_DESIGN 4.5.24: the UI shows catalog copy, not raw errors).
    init(client error: any Error) {
        switch error {
        case let shell as ShellError:
            self = shell
        case let client as PlumbClientError:
            switch client {
            case let .rpc(rpc): self.init(rpc: rpc)
            case .connectionLost: self = .connectionLost
            case .stopped: self = .stopped
            case .protocolViolation:
                self.init(plumbCode: .unavailable, messageKey: ClientKey.protocolFault, retryable: false)
            case .requestTooLarge:
                self.init(plumbCode: .invalidParams, messageKey: ClientKey.protocolFault, retryable: false)
            }
        default:
            self.init(plumbCode: .unavailable, messageKey: ClientKey.protocolFault, retryable: false)
        }
    }
}
