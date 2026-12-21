import SwiftUI

@main
struct TravelPaperApp: App {
    @State private var environment = AppEnvironment.live()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(environment)
                .environment(environment.network)
                .environment(environment.session)
        }
    }
}
