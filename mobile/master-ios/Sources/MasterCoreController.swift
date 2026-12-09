import Foundation
import RelayMeshMasterCore

final class MasterCoreController: ObservableObject {
    @Published var bridgeURL: URL?
    @Published var sessionToken: String = ""
    @Published var errorMessage: String?

    private var core: MastercoreMasterCore?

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
                let dataDir = appSupport.appendingPathComponent("RelayMeshMaster", isDirectory: true)
                try FileManager.default.createDirectory(at: dataDir, withIntermediateDirectories: true)

                let webAssetsDir = Bundle.main.resourceURL?
                    .appendingPathComponent("WebAssets", isDirectory: true).path ?? ""

                let instance = MastercoreNewMasterCore()
                var startErr: NSError?
                let rawURL = instance?.start(dataDir.path, webAssetsDir: webAssetsDir, error: &startErr) ?? ""
                if let err = startErr {
                    DispatchQueue.main.async {
                        self.errorMessage = "启动核心失败: \(err.localizedDescription)"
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

    deinit {
        core?.stop()
    }
}
