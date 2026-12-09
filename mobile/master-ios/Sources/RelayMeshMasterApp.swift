import SwiftUI

@main
struct RelayMeshMasterApp: App {
    @StateObject private var controller = MasterCoreController()

    var body: some Scene {
        WindowGroup {
            ZStack {
                Color(red: 9/255, green: 13/255, blue: 22/255)
                    .ignoresSafeArea()
                if let url = controller.bridgeURL, !controller.sessionToken.isEmpty {
                    MasterWebView(url: url, token: controller.sessionToken)
                        .ignoresSafeArea(.container, edges: .bottom)
                } else {
                    VStack(spacing: 14) {
                        ProgressView()
                            .tint(.cyan)
                        Text(controller.errorMessage ?? "正在启动 RelayMesh Master...")
                            .font(.subheadline)
                            .foregroundColor(.white.opacity(0.8))
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 24)
                    }
                }
            }
            .preferredColorScheme(.dark)
            .onAppear {
                controller.startIfNeeded()
            }
        }
    }
}
