import Foundation
import UIKit
import RelayMeshNodeCore

final class NodeCoreController: ObservableObject {
    @Published var bridgeURL: URL?
    @Published var sessionToken: String = ""
    @Published var errorMessage: String?

    private var core: NodecoreNodeCore?

    func startIfNeeded() {
        if core != nil && bridgeURL != nil { return }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self = self else { return }
            do {
                let appSupport = try FileManager.default.url(
                    for: .applicationSupportDirectory,
                    in: .userDomainMask,
                    appropriateFor: nil,
                    create: true
                )
                let dataDir = appSupport.appendingPathComponent("RelayMeshNode", isDirectory: true)
                try FileManager.default.createDirectory(at: dataDir, withIntermediateDirectories: true)

                let webAssetsDir = Bundle.main.resourceURL?
                    .appendingPathComponent("WebAssets", isDirectory: true).path ?? ""

                let deviceName = DispatchQueue.main.sync { UIDevice.current.name }
                let instance = NodecoreNewNodeCore()
                instance?.configurePlatform("ios", archName: "arm64", deviceModel: deviceName)

                var startErr: NSError?
                let rawURL = instance?.start(dataDir.path, webAssetsDir: webAssetsDir, error: &startErr) ?? ""
                if let err = startErr {
                    DispatchQueue.main.async {
                        self.errorMessage = "启动 Node 核心失败: \(err.localizedDescription)"
                    }
                    return
                }
                let token = instance?.sessionToken() ?? ""
                DispatchQueue.main.async {
                    self.core = instance
                    self.sessionToken = token
                    self.bridgeURL = URL(string: rawURL)
                }
            } catch {
                DispatchQueue.main.async {
                    self.errorMessage = "初始化存储目录失败: \(error.localizedDescription)"
                }
            }
        }
    }

    func importQuickJoin(_ rawURI: String) {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var err: NSError?
            _ = self?.core?.importQuickJoin(rawURI, error: &err)
        }
    }

    deinit {
        core?.stop()
    }
}
