/// SplitMix64: used to seed xoshiro256** and as a 64-bit mixer (MinHash, stream derivation).
public struct SplitMix64: Sendable {
    public private(set) var state: UInt64

    public init(seed: UInt64) {
        state = seed
    }

    public mutating func next() -> UInt64 {
        state &+= 0x9E37_79B9_7F4A_7C15
        return Self.mix(state)
    }

    /// The SplitMix64 finaliser on its own (a bijective 64-bit mixer).
    public static func mix(_ value: UInt64) -> UInt64 {
        var z = value
        z = (z ^ (z >> 30)) &* 0xBF58_476D_1CE4_E5B9
        z = (z ^ (z >> 27)) &* 0x94D0_49BB_1331_11EB
        return z ^ (z >> 31)
    }
}

/// The generator's only source of randomness: xoshiro256** seeded through SplitMix64.
/// Never use SystemRandomNumberGenerator, `Date()`, `UUID()` or `hashValue` in the generator; derive a stream instead.
/// It deliberately does not conform to RandomNumberGenerator: the standard library's `random(using:)` and
/// `shuffled(using:)` algorithms are not guaranteed stable across toolchains, so only the helpers below are used.
public struct SeededRNG: Sendable {
    private var s0: UInt64
    private var s1: UInt64
    private var s2: UInt64
    private var s3: UInt64

    public init(seed: UInt64) {
        var mixer = SplitMix64(seed: seed)
        s0 = mixer.next()
        s1 = mixer.next()
        s2 = mixer.next()
        s3 = mixer.next()
    }

    /// Raw state constructor, for the reference vectors only. The state must not be all zero.
    public init(state: (UInt64, UInt64, UInt64, UInt64)) {
        precondition(state != (0, 0, 0, 0), "xoshiro256** state must not be all zero")
        (s0, s1, s2, s3) = state
    }

    /// An independent stream for `label` (a scenario name, "authors", …). Stable across runs, processes and machines.
    public init(seed: UInt64, label: String) {
        self.init(seed: SplitMix64.mix(seed ^ FNV1a.hash64(label)))
    }

    public mutating func next() -> UInt64 {
        let result = rotl(s1 &* 5, 7) &* 9
        let t = s1 << 17
        s2 ^= s0
        s3 ^= s1
        s1 ^= s2
        s0 ^= s3
        s2 ^= t
        s3 = rotl(s3, 45)
        return result
    }

    private func rotl(_ x: UInt64, _ k: UInt64) -> UInt64 {
        (x << k) | (x >> (64 - k))
    }

    /// A uniform value below `bound` (Lemire's multiply-and-reject). Implemented here rather than through
    /// `Int.random(in:using:)`, whose algorithm the standard library may change between toolchains.
    public mutating func below(_ bound: UInt64) -> UInt64 {
        precondition(bound > 0, "below(0)")
        var product = next().multipliedFullWidth(by: bound)
        if product.low < bound {
            let threshold = (0 &- bound) % bound
            while product.low < threshold {
                product = next().multipliedFullWidth(by: bound)
            }
        }
        return product.high
    }

    public mutating func int(in range: ClosedRange<Int>) -> Int {
        let span = UInt64(bitPattern: Int64(range.upperBound &- range.lowerBound)) &+ 1
        if span == 0 { return Int(Int64(bitPattern: next())) }
        return range.lowerBound &+ Int(Int64(bitPattern: below(span)))
    }

    public mutating func int(in range: Range<Int>) -> Int {
        precondition(!range.isEmpty, "int(in:) with an empty range")
        return int(in: range.lowerBound ... range.upperBound - 1)
    }

    /// True with probability `numerator / denominator` (integer arithmetic only).
    public mutating func chance(_ numerator: Int, in denominator: Int) -> Bool {
        precondition(denominator > 0 && numerator >= 0)
        return int(in: 0 ..< denominator) < numerator
    }

    public mutating func pick<T>(_ items: [T]) -> T {
        precondition(!items.isEmpty, "pick from an empty array")
        return items[int(in: 0 ..< items.count)]
    }

    /// Fisher–Yates with this generator. Sort Set/Dictionary contents before shuffling them.
    public mutating func shuffled<T>(_ items: [T]) -> [T] {
        var out = items
        if out.count < 2 { return out }
        for i in stride(from: out.count - 1, to: 0, by: -1) {
            out.swapAt(i, int(in: 0 ... i))
        }
        return out
    }
}
