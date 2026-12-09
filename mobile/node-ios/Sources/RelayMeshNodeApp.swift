import SwiftUI

@main
struct RelayMeshNodeApp: App {
    @StateObject private var controller = NodeCoreController()

    var body: some Scene {
        WindowGroup {
            ZStack {
                Color(red: 9/255, green: 13/255, blue: 22/255)
                    .ignoresSafeArea()
                if let url = controller.bridgeURL, !controller.sessionToken.isEmpty {
                    NodeWebView(url: url, token: controller.sessionToken)
                        .ignoresSafeArea(.container, edges: .bottom)
                } else {
                    VStack(spacing: 14) {
                        ProgressView()
                            .tint(.cyan)
                        Text(controller.errorMessage ?? "正在启动 RelayMesh Node...")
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
            .onOpenURL { incoming in
                if incoming.scheme?.lowercased() == "relaymesh" {
                    controller.importQuickJoin(incoming.absoluteString)
                }
            }
        }
    }
}
