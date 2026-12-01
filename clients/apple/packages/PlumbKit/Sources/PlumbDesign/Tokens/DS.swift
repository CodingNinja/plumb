import SwiftUI

/// Design-system constants. Call sites use these names, never literals (APP_DESIGN §5.5, §5.12).
public enum DS {
    /// 4pt grid plus two half-steps: exactly the set the spacing gate accepts.
    public enum Space {
        public static let xxs: CGFloat = 2
        public static let xs: CGFloat = 4
        public static let xsPlus: CGFloat = 6
        public static let s: CGFloat = 8
        public static let m: CGFloat = 12
        public static let l: CGFloat = 16
        public static let lPlus: CGFloat = 20
        public static let xl: CGFloat = 24
        public static let xxl: CGFloat = 32
        public static let xxxl: CGFloat = 48
    }

    public enum Radius {
        public static let xs: CGFloat = 4
        public static let s: CGFloat = 6
        public static let m: CGFloat = 10
        public static let l: CGFloat = 14
        public static let xl: CGFloat = 20
    }

    /// Non-spacing component metrics (APP_DESIGN §5.5).
    public enum Metric {
        public static let rowCompact: CGFloat = 28
        public static let rowRegular: CGFloat = 44
        public static let cardMinHeight: CGFloat = 112
        public static let hairline: CGFloat = 0.5
    }

    public enum Reader {
        public static let measure: CGFloat = 560
        public static let wideMeasure: CGFloat = 840
        public static let gutter: CGFloat = 28
    }

    /// Motion tokens (APP_DESIGN §5.9). Nothing longer than 0.6 s, nothing repeats.
    public enum Motion {
        public static let instant: Animation = .linear(duration: 0.1)
        public static let quick: Animation = .snappy(duration: 0.2)
        public static let standard: Animation = .smooth(duration: 0.3)
        public static let gentle: Animation = .smooth(duration: 0.45)
        public static let strata: Animation = .spring(duration: 0.5, bounce: 0.15)
        public static let ringFill: Animation = .easeOut(duration: 0.6)
        /// What Reduce Motion substitutes for every motion above.
        public static let reduced: Animation = .easeInOut(duration: 0.15)
    }
}
