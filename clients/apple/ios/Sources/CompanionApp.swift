import PlumbCore
import PlumbDesign
import SwiftUI

@main
struct CompanionApp: App {
    var body: some Scene {
        WindowGroup {
            // SCAFFOLD(M10): replaced by the five-tab companion shell.
            VStack(spacing: DS.Space.m) {
                Text(Brand.name).font(.ds.pageTitle)
                Text(Brand.tagline).font(.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.ds.bgContent)
        }
    }
}
