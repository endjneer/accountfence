// The Mac app: an icon in the menu bar and a window of its own. All the work is done by the
// accountfence program next to it; here there is only what needs AppKit.
import Cocoa
import ServiceManagement
import WebKit

struct Profile: Decodable {
    let id, name, color: String
    let folders: [String]
}

struct Listing: Decodable {
    var language = "en"
    var vscode = "" // "yes" when connected
    var profiles: [Profile] = []
}

let program = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/accountfence")
let italian = [
    "Open AccountFence": "Apri AccountFence",
    "No accounts yet": "Ancora nessun account",
    "Open Claude": "Apri Claude",
    "Open in VS Code": "Apri in VS Code",
    "Open at login": "Apri all'avvio",
    "Quit AccountFence": "Esci da AccountFence",
    "Settings…": "Impostazioni…",
    "Hide AccountFence": "Nascondi AccountFence",
    "About AccountFence": "Informazioni su AccountFence",
    "Edit": "Modifica", "Undo": "Annulla", "Redo": "Ripristina", "Cut": "Taglia", "Copy": "Copia",
    "Paste": "Incolla", "Select All": "Seleziona tutto",
    "Window": "Finestra", "Close": "Chiudi", "Minimize": "Contrai",
    "AccountFence could not start.": "AccountFence non è partita.",
]

final class App: NSObject, NSApplicationDelegate, NSMenuDelegate, NSWindowDelegate, WKNavigationDelegate, WKScriptMessageHandler {
    var item: NSStatusItem!
    var window: NSWindow?
    var server: Process?
    var opened = false
    var listing = Listing()

    func t(_ s: String) -> String { listing.language == "it" ? italian[s] ?? s : s }

    // MARK: start and end

    func applicationDidFinishLaunching(_ note: Notification) {
        refresh()
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        item.button?.image = logo()
        item.button?.toolTip = "AccountFence"
        let menu = NSMenu()
        menu.delegate = self
        item.menu = menu
        mainMenu()
        // Started by macOS at login: the icon is enough.
        let event = NSAppleEventManager.shared().currentAppleEvent
        let atLogin = event?.eventID == AEEventID(kAEOpenApplication)
            && event?.paramDescriptor(forKeyword: AEKeyword(keyAEPropData))?.enumCodeValue == OSType(keyAELaunchedAsLogInItem)
        if !atLogin { showWindow() }
    }

    func applicationShouldHandleReopen(_ app: NSApplication, hasVisibleWindows: Bool) -> Bool {
        showWindow()
        return false
    }

    func applicationWillTerminate(_ note: Notification) { server?.terminate() }

    // MARK: the program

    func refresh() {
        let p = Process(), out = Pipe()
        p.executableURL = program
        p.arguments = ["list", "--json"]
        p.standardOutput = out
        p.standardError = FileHandle.nullDevice
        guard (try? p.run()) != nil else { return }
        let data = out.fileHandleForReading.readDataToEndOfFile()
        if let l = try? JSONDecoder().decode(Listing.self, from: data) { listing = l }
    }

    @objc func run(_ sender: NSMenuItem) {
        guard let args = sender.representedObject as? [String] else { return }
        let p = Process()
        p.executableURL = program
        p.arguments = args
        try? p.run()
    }

    func failed(_ why: String) {
        NSApp.activate(ignoringOtherApps: true)
        let a = NSAlert()
        a.messageText = t("AccountFence could not start.")
        a.informativeText = why.replacingOccurrences(of: "⛔", with: "").trimmingCharacters(in: .whitespacesAndNewlines)
        a.runModal()
        if !opened { NSApp.terminate(nil) }
    }

    // MARK: menu bar icon

    // The two circles of the logo; where they meet stays empty.
    func logo() -> NSImage {
        let image = NSImage(size: NSSize(width: 22, height: 16), flipped: false) { _ in
            let path = NSBezierPath()
            path.windingRule = .evenOdd
            path.appendOval(in: NSRect(x: 1.5, y: 2, width: 12, height: 12))
            path.appendOval(in: NSRect(x: 8.5, y: 2, width: 12, height: 12))
            path.fill()
            return true
        }
        image.isTemplate = true
        image.accessibilityDescription = "AccountFence"
        return image
    }

    func dot(_ hex: String) -> NSImage {
        let n = Int(hex.dropFirst(), radix: 16) ?? 0x3b82f6
        let color = NSColor(srgbRed: CGFloat(n >> 16 & 255) / 255, green: CGFloat(n >> 8 & 255) / 255, blue: CGFloat(n & 255) / 255, alpha: 1)
        return NSImage(size: NSSize(width: 12, height: 12), flipped: false) { r in
            color.setFill()
            NSBezierPath(ovalIn: r.insetBy(dx: 1, dy: 1)).fill()
            return true
        }
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        guard menu === item.menu else { return }
        refresh()
        menu.removeAllItems()
        if listing.profiles.isEmpty { menu.addItem(withTitle: t("No accounts yet"), action: nil, keyEquivalent: "") }
        for p in listing.profiles {
            let e = NSMenuItem(title: p.name, action: nil, keyEquivalent: "")
            e.image = dot(p.color)
            func entry(_ e: NSMenuItem, _ args: [String]) {
                e.action = #selector(run)
                e.target = self
                e.representedObject = args
            }
            if p.folders.count == 1 && listing.vscode != "yes" { // only one thing to do: no submenu
                entry(e, ["--terminal", "open", "--index", "0", p.id])
            } else {
                let sub = NSMenu()
                for (i, folder) in p.folders.enumerated() {
                    if i > 0 { sub.addItem(.separator()) }
                    sub.addItem(withTitle: (folder as NSString).abbreviatingWithTildeInPath, action: nil, keyEquivalent: "")
                    entry(sub.addItem(withTitle: t("Open Claude"), action: nil, keyEquivalent: ""), ["--terminal", "open", "--index", String(i), p.id])
                    if listing.vscode == "yes" {
                        entry(sub.addItem(withTitle: t("Open in VS Code"), action: nil, keyEquivalent: ""), ["vscode", "open", p.id, String(i)])
                    }
                }
                e.submenu = sub
            }
            menu.addItem(e)
        }
        menu.addItem(.separator())
        add(menu, "Open AccountFence", #selector(showWindow))
        if #available(macOS 13, *) {
            add(menu, "Open at login", #selector(toggleLogin)).state = SMAppService.mainApp.status == .enabled ? .on : .off
        }
        menu.addItem(.separator())
        menu.addItem(withTitle: t("Quit AccountFence"), action: #selector(NSApplication.terminate), keyEquivalent: "q")
    }

    @discardableResult
    func add(_ menu: NSMenu, _ title: String, _ action: Selector) -> NSMenuItem {
        let e = menu.addItem(withTitle: t(title), action: action, keyEquivalent: "")
        e.target = self
        return e
    }

    @objc func toggleLogin() {
        guard #available(macOS 13, *) else { return }
        setLogin(SMAppService.mainApp.status != .enabled)
        tellLogin()
    }

    func setLogin(_ on: Bool) {
        guard #available(macOS 13, *) else { return }
        let service = SMAppService.mainApp
        do {
            if on { try service.register() } else { try service.unregister() }
        } catch {
            // Turned off by the user in System Settings: only there it can be allowed again.
            if service.status == .requiresApproval { return SMAppService.openSystemSettingsLoginItems() }
            NSApp.activate(ignoringOtherApps: true)
            NSAlert(error: error).runModal()
        }
    }

    // The settings in the page show the same choice as the menu.
    func tellLogin() {
        var state = ""
        if #available(macOS 13, *) {
            switch SMAppService.mainApp.status {
            case .enabled: state = "on"
            case .requiresApproval: state = "blocked"
            default: state = "off"
            }
        }
        (window?.contentView as? WKWebView)?.evaluateJavaScript("loginState('\(state)')")
    }

    @objc func showSettings() {
        showWindow()
        (window?.contentView as? WKWebView)?.evaluateJavaScript("openSettings()")
    }

    // Without these menus the window would not have copy and paste, nor ⌘W and ⌘Q.
    func mainMenu() {
        let bar = NSMenu()
        func menu(_ title: String, _ entries: [(String, Selector, String)]) {
            let m = NSMenu(title: t(title))
            for (name, action, key) in entries { m.addItem(withTitle: t(name), action: action, keyEquivalent: key) }
            let holder = NSMenuItem()
            holder.submenu = m
            bar.addItem(holder)
        }
        menu("AccountFence", [("About AccountFence", #selector(NSApplication.orderFrontStandardAboutPanel(_:)), ""),
                              ("Settings…", #selector(showSettings), ","),
                              ("Hide AccountFence", #selector(NSApplication.hide(_:)), "h"),
                              ("Quit AccountFence", #selector(NSApplication.terminate(_:)), "q")])
        menu("Edit", [("Undo", Selector(("undo:")), "z"), ("Redo", Selector(("redo:")), "Z"),
                      ("Cut", #selector(NSText.cut(_:)), "x"), ("Copy", #selector(NSText.copy(_:)), "c"),
                      ("Paste", #selector(NSText.paste(_:)), "v"), ("Select All", #selector(NSText.selectAll(_:)), "a")])
        menu("Window", [("Close", #selector(NSWindow.performClose(_:)), "w"), ("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m")])
        NSApp.mainMenu = bar
    }

    // MARK: window

    // Each window has its own server, which prints the address to open and ends with the window.
    @objc func showWindow() {
        if let w = window {
            NSApp.activate(ignoringOtherApps: true)
            w.makeKeyAndOrderFront(nil)
            return
        }
        guard server == nil else { return } // already starting
        let p = Process(), out = Pipe(), err = Pipe()
        p.executableURL = program
        p.arguments = ["window", "--no-browser"]
        p.standardOutput = out
        p.standardError = err
        do { try p.run() } catch { return failed(error.localizedDescription) }
        server = p
        DispatchQueue.global().async {
            var text = ""
            var url: URL?
            while url == nil {
                let data = out.fileHandleForReading.availableData
                if data.isEmpty { break }
                text += String(decoding: data, as: UTF8.self)
                // Only a complete line: the address could arrive in two pieces.
                if text.hasSuffix("\n"), let r = text.range(of: "http://\\S+", options: .regularExpression) { url = URL(string: String(text[r])) }
            }
            let why = url == nil ? String(decoding: err.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self) : ""
            DispatchQueue.main.async {
                if let u = url { self.open(u) } else { self.server = nil; self.failed(why) }
            }
        }
    }

    func open(_ url: URL) {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.userContentController.add(self, name: "app")
        let web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 940, height: 720), styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: false)
        w.title = "AccountFence"
        w.titleVisibility = .hidden // the page has the logo and the name
        w.titlebarAppearsTransparent = true
        w.isReleasedWhenClosed = false
        w.minSize = NSSize(width: 420, height: 420)
        // Same colours as the page, so that the title bar is one with it.
        w.backgroundColor = NSColor(name: nil) { a in
            a.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
                ? NSColor(srgbRed: 0x13 / 255, green: 0x13 / 255, blue: 0x16 / 255, alpha: 1)
                : NSColor(srgbRed: 0xf4 / 255, green: 0xf4 / 255, blue: 0xf8 / 255, alpha: 1)
        }
        w.contentView = web
        w.delegate = self
        w.center()
        w.setFrameAutosaveName("main")
        window = w
        opened = true
        web.load(URLRequest(url: url))
        NSApp.setActivationPolicy(.regular) // with a window open it is also in the Dock
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
    }

    func windowWillClose(_ note: Notification) {
        guard note.object as? NSWindow === window else { return }
        window?.contentView = nil
        window = nil
        server?.terminate()
        server = nil
        NSApp.setActivationPolicy(.accessory)
    }

    func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
        guard let d = m.body as? [String: Any] else { return }
        if let theme = d["theme"] as? String {
            let names: [String: NSAppearance.Name] = ["light": .aqua, "dark": .darkAqua]
            window?.appearance = names[theme].flatMap { NSAppearance(named: $0) }
        }
        if let login = d["login"] as? String {
            if login != "ask" { setLogin(login == "on") }
            tellLogin()
        }
        if d["quit"] != nil { NSApp.terminate(nil) }
    }

    // The window shows only our page.
    func webView(_ web: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        decisionHandler(action.request.url?.host == "127.0.0.1" ? .allow : .cancel)
    }

    func webViewWebContentProcessDidTerminate(_ web: WKWebView) { window?.close() }
}

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
