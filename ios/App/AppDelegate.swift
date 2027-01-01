import SwiftUI
import UIKit

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        signal(SIGPIPE, SIG_IGN)
        // The path of a line may have a hundred letters at most, and that of the folder alone can have more.
        _ = FileManager.default.changeCurrentDirectoryPath(NSTemporaryDirectory())
        #if targetEnvironment(simulator)
        LiveFilm.tried()
        #endif
        return true
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let w = UIWindow(windowScene: scene)
        window = w
        w.overrideUserInterfaceStyle = .dark
        // Its first page comes once, and again when it is asked for on the home screen.
        show(panel: UserDefaults.standard.bool(forKey: "met") && options.shortcutItem == nil)
        w.makeKeyAndVisible()
    }

    func windowScene(_ scene: UIWindowScene, performActionFor item: UIApplicationShortcutItem, completionHandler: @escaping (Bool) -> Void) {
        show(panel: false)
        completionHandler(true)
    }

    private func show(panel: Bool) {
        if panel {
            window?.rootViewController = PanelController()
            return
        }
        Igor.shared.stop()
        window?.rootViewController = UIHostingController(rootView: FirstPage { [weak self] in
            UserDefaults.standard.set(true, forKey: "met")
            self?.show(panel: true)
        })
    }

    func sceneWillEnterForeground(_ scene: UIScene) { (window?.rootViewController as? PanelController)?.begin() }
    func sceneDidBecomeActive(_ scene: UIScene) { Igor.shared.front() }
    /// Apple stops an app soon after it has left the front, wherever it is by then. So it ends in good order.
    func sceneDidEnterBackground(_ scene: UIScene) { Igor.shared.stop() }
}
