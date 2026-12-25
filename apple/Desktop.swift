import AppKit
import WebKit
import UniformTypeIdentifiers

private let home = URL(string: "http://127.0.0.1:18444/")!
private let smoke = CommandLine.arguments.contains("--smoke")
private func media(_ url: URL) -> Bool {
    url.scheme == "http" && url.host == "127.0.0.1" && url.port == 8188 &&
        url.user == nil && url.password == nil
}

final class Desktop: NSObject, NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {
    private let core = Process()
    private let input = Pipe()
    private let output = Pipe()
    private var main: NSWindow!
    private var view: WKWebView!
    private var viewer: NSWindow?
    private var ready = false
    private var ending = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        let menu = NSMenu()
        let app = NSMenu()
        let appItem = NSMenuItem()
        menu.addItem(appItem)
        appItem.submenu = app
        app.addItem(withTitle: "Hide RenderLink", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: "Quit RenderLink", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        let edit = NSMenu(title: "Edit")
        let editItem = NSMenuItem()
        menu.addItem(editItem)
        editItem.submenu = edit
        for (title, key, action) in [("Undo","z","undo:"),("Redo","Z","redo:"),("Cut","x","cut:"),("Copy","c","copy:"),("Paste","v","paste:"),("Select All","a","selectAll:")] {
            edit.addItem(withTitle: title, action: NSSelectorFromString(action), keyEquivalent: key)
        }
        NSApp.mainMenu = menu
        let config = WKWebViewConfiguration()
        config.userContentController.add(self, name: "savePNG")
        view = WKWebView(frame: .zero, configuration: config)
        main = makeWindow(view, "RenderLink")
        main.delegate = self
        main.setFrameAutosaveName("RenderLinkWorkspace")
        main.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        core.executableURL = Bundle.main.executableURL!.deletingLastPathComponent().appendingPathComponent("RenderLinkCore")
        core.arguments = ["--desktop"]
        core.standardInput = input
        core.standardOutput = output
        core.terminationHandler = { [weak self] _ in
            DispatchQueue.main.async {
                guard let self = self, !self.ending else { return }
                if !self.ready || self.core.terminationStatus != 0 {
                    self.fail("Could not keep the local engine running. Quit any earlier RenderLink and try again.")
                } else { self.finish(0) }
            }
        }
        do { try core.run() } catch { fail(error.localizedDescription); return }
        DispatchQueue.global().async {
            let bytes = self.output.fileHandleForReading.readData(ofLength: 65)
            let key = String(decoding: bytes, as: UTF8.self).trimmingCharacters(in: .newlines)
            DispatchQueue.main.async {
                guard !self.ending else { return }
                guard key.count == 64, key.allSatisfy({ $0.isHexDigit }) else {
                    self.fail("Quit the previous version of RenderLink before starting this one.")
                    return
                }
                var request = URLRequest(url: home)
                request.setValue(key, forHTTPHeaderField: "X-Control")
                self.view.load(request)
                self.probe()
            }
        }
        DispatchQueue.main.asyncAfter(deadline: .now()+45) {
            if !self.ready && !self.ending { self.fail("The RenderLink window could not finish starting.") }
        }
    }

    private func probe() {
        if ending || ready { return }
        view.evaluateJavaScript("document.documentElement.dataset.ready === 'yes' && !!document.getElementById('mac')") { value, _ in
            if value as? Bool == true {
                self.ready = true
                if smoke { self.finish(0) }
            } else { DispatchQueue.main.asyncAfter(deadline: .now()+0.3) { self.probe() } }
        }
    }

    private func makeWindow(_ web: WKWebView, _ title: String) -> NSWindow {
        let frame = NSScreen.main?.visibleFrame ?? NSRect(x:0,y:0,width:1280,height:800)
        let win = NSWindow(contentRect: NSRect(x:0,y:0,width:min(1440,frame.width*0.94),height:min(980,frame.height*0.91)),
                           styleMask:[.titled,.resizable,.closable,.miniaturizable], backing:.buffered,defer:false)
        win.isReleasedWhenClosed = false
        win.title = title
        win.minSize = NSSize(width:650,height:480)
        web.navigationDelegate = self
        web.uiDelegate = self
        win.contentView = web
        win.center()
        return win
    }

    private func fail(_ message: String) {
        guard !ending else { return }
        ending = true
        if !smoke {
            let alert = NSAlert()
            alert.messageText = "RenderLink"
            alert.informativeText = message
            alert.runModal()
        }
        finish(1)
    }

    private func finish(_ status: Int32) {
        ending = true
        input.fileHandleForWriting.closeFile()
        exit(status)
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        NSApp.terminate(nil)
        return false
    }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        if !ready || ending { return .terminateNow }
        main.makeKeyAndOrderFront(nil)
        view.evaluateJavaScript("window.requestDesktopQuit()")
        return .terminateCancel
    }
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        main.deminiaturize(nil)
        main.makeKeyAndOrderFront(nil)
        return true
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        if webView === view { fail("The interface stopped responding. Reopen RenderLink.") }
    }
    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { decisionHandler(.cancel); return }
        if action.targetFrame == nil {
            decisionHandler(.cancel)
            if media(url) && webView === view {
                let player = WKWebView(frame: .zero, configuration: WKWebViewConfiguration())
                viewer?.close()
                viewer = makeWindow(player, url.path == "/view" ? "RenderLink • Preview" : "ComfyUI")
                viewer?.makeKeyAndOrderFront(nil)
                player.load(URLRequest(url: url))
            } else if url.scheme == "https" && ["docs.comfy.org","www.nvidia.com"].contains(url.host ?? "") {
                NSWorkspace.shared.open(url)
            }
            return
        }
        let allowed = webView === view ? (url == home && action.navigationType != .reload) : media(url)
        decisionHandler(allowed ? .allow : .cancel)
    }
    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.canChooseDirectories = false
        panel.begin { answer in completionHandler(answer == .OK ? panel.urls : nil) }
    }
    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let alert = NSAlert()
        alert.messageText = message
        alert.addButton(withTitle:"Continue")
        alert.addButton(withTitle:"Cancel")
        completionHandler(alert.runModal() == .alertFirstButtonReturn)
    }
    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let alert = NSAlert()
        alert.messageText = message
        alert.runModal()
        completionHandler()
    }
    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.webView === view, message.frameInfo.isMainFrame, view.url == home,
              let encoded = message.body as? String, encoded.utf8.count < 64000000,
              let png = Data(base64Encoded: encoded), png.starts(with:[137,80,78,71,13,10,26,10]) else { return }
        let panel = NSSavePanel()
        panel.allowedContentTypes = [.png]
        panel.nameFieldStringValue = "RenderLink-2x.png"
        panel.beginSheetModal(for: main) { response in
            guard response == .OK, let url = panel.url else { return }
            do { try png.write(to: url, options: .atomic) } catch { NSApp.presentError(error) }
        }
    }
}
let app = NSApplication.shared
let delegate = Desktop()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
