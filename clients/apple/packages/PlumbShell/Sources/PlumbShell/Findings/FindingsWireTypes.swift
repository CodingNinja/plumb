import PlumbClient

// PlumbCore and PlumbClient both name `Basis` and `Severity`, and a file that imports PlumbRender sees both (and
// `PlumbClient.Basis` does not resolve, because PlumbClient is also the name of the client actor). These aliases are made
// in a file that imports only PlumbClient, so the Findings screens can name the wire types anywhere.
typealias WireBasis = Basis
typealias WireSeverity = Severity
