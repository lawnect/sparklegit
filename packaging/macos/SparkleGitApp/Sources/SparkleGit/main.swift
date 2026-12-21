import AppKit
import CoreText
import Foundation
import SwiftTerm
import WebKit

private enum DefaultsKey {
    static let fontName = "fontName"
    static let fontSize = "fontSize"
}

private enum TerminalShortcut {
    static let newTab: [UInt8] = [0x14]         // Ctrl+T
    static let closeTab: [UInt8] = [0x17]       // Ctrl+W
    static let nextTab: [UInt8] = [0x0E]        // Ctrl+N
    static let previousTab: [UInt8] = [0x10]    // Ctrl+P
    static let find: [UInt8] = [0x06]           // Ctrl+F
    static let refresh: [UInt8] = [0x12]        // Ctrl+R
    static let toggleSidebar: [UInt8] = [0x02]  // Ctrl+B
    static let settings: [UInt8] = [0x1B, 0x2C] // Alt+,
}

private enum FontConfig {
    static let defaultSize: CGFloat = 13.5
    static let minSize: CGFloat = 9.0
    static let maxSize: CGFloat = 28.0
    static let step: CGFloat = 1.0
    static let primaryPostScriptName = "JetBrainsMonoNFM-Regular"
    static let fallbackFamilyName = "JetBrainsMono Nerd Font Mono"
    static let koreanDefaultFontName = "D2Coding"
    static let syncPollInterval: TimeInterval = 0.35
}

private enum ThemeColor {
    static let background = NSColor(srgbRed: 17.0 / 255.0, green: 19.0 / 255.0, blue: 24.0 / 255.0, alpha: 1.0)
    static let foreground = NSColor(srgbRed: 230.0 / 255.0, green: 237.0 / 255.0, blue: 243.0 / 255.0, alpha: 1.0)
}

@MainActor
private func registerBundledFonts() {
    guard let fontsDir = Bundle.main.resourceURL?.appendingPathComponent("Fonts", isDirectory: true),
          FileManager.default.fileExists(atPath: fontsDir.path) else {
        return
    }

    guard let entries = try? FileManager.default.contentsOfDirectory(
        at: fontsDir,
        includingPropertiesForKeys: nil,
        options: [.skipsHiddenFiles]
    ) else {
        return
    }

    let fontFiles = entries
        .filter { ["ttf", "otf", "ttc"].contains($0.pathExtension.lowercased()) }
        .sorted { $0.lastPathComponent < $1.lastPathComponent }

    for fontURL in fontFiles {
        CTFontManagerRegisterFontsForURL(fontURL as CFURL, .process, nil)
    }
}

@MainActor
private func clampFontSize(_ size: CGFloat) -> CGFloat {
    min(max(size, FontConfig.minSize), FontConfig.maxSize)
}

@MainActor
private func savedFontSize() -> CGFloat {
    let defaults = UserDefaults.standard
    guard defaults.object(forKey: DefaultsKey.fontSize) != nil else {
        return FontConfig.defaultSize
    }
    let stored = defaults.double(forKey: DefaultsKey.fontSize)
    if stored <= 0 {
        return FontConfig.defaultSize
    }
    return clampFontSize(CGFloat(stored))
}

@MainActor
private func savedFontName() -> String? {
    guard let raw = UserDefaults.standard.string(forKey: DefaultsKey.fontName) else {
        return nil
    }
    let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    return trimmed.isEmpty ? nil : trimmed
}

@MainActor
private func lookupFont(named name: String, size: CGFloat) -> NSFont? {
    if let direct = NSFont(name: name, size: size) {
        return direct
    }
    return NSFontManager.shared.font(withFamily: name, traits: [], weight: 5, size: size)
}

@MainActor
private func resolveFallbackFonts(for primaryFont: NSFont) -> [NSFont] {
    if primaryFont.fontName == FontConfig.primaryPostScriptName {
        return []
    }
    let size = primaryFont.pointSize
    if let nerdFont = NSFont(name: FontConfig.primaryPostScriptName, size: size)
        ?? NSFont(name: FontConfig.fallbackFamilyName, size: size) {
        return [nerdFont]
    }
    return []
}

@MainActor
private func isKoreanDefaultLanguage() -> Bool {
    let configURL = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".config/sparklegit/config.json", isDirectory: false)
    if let data = try? Data(contentsOf: configURL),
       let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
       let rawLanguage = json["language"] as? String {
        let language = rawLanguage.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if language == "ko" {
            return true
        }
        if !language.isEmpty && language != "auto" {
            return false
        }
    }
    return Locale.preferredLanguages.first?.lowercased().hasPrefix("ko") == true
}

@MainActor
private func defaultTerminalFontName() -> String {
    isKoreanDefaultLanguage() ? FontConfig.koreanDefaultFontName : FontConfig.fallbackFamilyName
}

@MainActor
private func resolveTerminalFont(size: CGFloat) -> NSFont {
    let clamped = clampFontSize(size)
    if let customName = savedFontName(),
       let customFont = lookupFont(named: customName, size: clamped) {
        return customFont
    }
    if isKoreanDefaultLanguage(),
       let d2coding = lookupFont(named: FontConfig.koreanDefaultFontName, size: clamped) {
        return d2coding
    }
    if let primary = NSFont(name: FontConfig.primaryPostScriptName, size: clamped) {
        return primary
    }
    if let familyFallback = NSFont(name: FontConfig.fallbackFamilyName, size: clamped) {
        return familyFallback
    }
    return NSFont.monospacedSystemFont(ofSize: clamped, weight: .regular)
}

@MainActor
private func formatFontSize(_ size: CGFloat) -> String {
    let clamped = Double(clampFontSize(size))
    if clamped.rounded() == clamped {
        return String(format: "%.0f", clamped)
    }
    return String(format: "%.1f", clamped)
}

private struct AppFontSyncPayload: Codable {
    var fontName: String?
    var fontSize: Double?

    enum CodingKeys: String, CodingKey {
        case fontName = "font_name"
        case fontSize = "font_size"
    }
}

private enum AppFontSync {
    static func fileURL() -> URL {
        let baseDir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Application Support", isDirectory: true)
        let appDir = baseDir.appendingPathComponent("sparklegit", isDirectory: true)
        try? FileManager.default.createDirectory(at: appDir, withIntermediateDirectories: true)
        return appDir.appendingPathComponent("app_font.json", isDirectory: false)
    }

    static func modificationDate(for url: URL) -> Date? {
        var mutableURL = url
        mutableURL.removeAllCachedResourceValues()
        return (try? mutableURL.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate
    }

    @MainActor
    @discardableResult
    static func writeCurrentFont() -> Date? {
        let url = fileURL()
        let payload = AppFontSyncPayload(
            fontName: savedFontName() ?? defaultTerminalFontName(),
            fontSize: Double(clampFontSize(savedFontSize()))
        )
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        guard let data = try? encoder.encode(payload) else {
            return nil
        }
        try? data.write(to: url, options: [.atomic])
        return modificationDate(for: url)
    }
}

@MainActor
private enum ShellEnvironmentBuilder {
    private static let cachedLoginPath: String? = resolveLoginZshPath()

    static func buildEnvironment() -> [String] {
        var env = ProcessInfo.processInfo.environment
        env.removeValue(forKey: "NO_COLOR")

        let homeDir = FileManager.default.homeDirectoryForCurrentUser.path
        let userName = env["USER"].flatMap { $0.isEmpty ? nil : $0 } ?? NSUserName()
        let shellPath = env["SHELL"].flatMap { $0.isEmpty ? nil : $0 } ?? "/bin/zsh"
        let fontFileURL = AppFontSync.fileURL()

        env["HOME"] = homeDir
        env["USER"] = userName
        env["SHELL"] = shellPath
        env["TERM"] = "xterm-256color"
        env["COLORTERM"] = "truecolor"
        env["LANG"] = resolveUTF8Locale(existing: env["LANG"])
        env["PATH"] = buildEnrichedPath(homeDir: homeDir, existingPath: env["PATH"])
        env["SPARKLEGIT_APP"] = "1"
        env["SPARKLEGIT_APP_FONT"] = savedFontName() ?? defaultTerminalFontName()
        env["SPARKLEGIT_APP_FONT_SIZE"] = formatFontSize(savedFontSize())
        env["SPARKLEGIT_APP_FONT_FILE"] = fontFileURL.path
        env["SPARKLEGIT_APP_REQUEST_FILE"] = NativeModalRequestSync.fileURL().path

        return env
            .sorted { $0.key < $1.key }
            .map { "\($0.key)=\($0.value)" }
    }

    private static func resolveUTF8Locale(existing: String?) -> String {
        if let existing, !existing.isEmpty, existing.uppercased().contains("UTF-8") {
            return existing
        }
        let lang = Locale.current.language.languageCode?.identifier ?? "en"
        let region = Locale.current.region?.identifier ?? "US"
        let candidate = "\(lang)_\(region).UTF-8"
        if candidate == "_.UTF-8" || lang.isEmpty || region.isEmpty {
            return "en_US.UTF-8"
        }
        return candidate
    }

    private static func buildEnrichedPath(homeDir: String, existingPath: String?) -> String {
        var candidates: [String] = [
            "/opt/homebrew/bin",
            "/opt/homebrew/sbin",
            "/usr/local/bin",
            "\(homeDir)/.local/bin",
            "\(homeDir)/.opencode/bin",
            "\(homeDir)/.bun/bin",
            "\(homeDir)/.antigravity/antigravity/bin",
            "\(homeDir)/go/bin"
        ]

        if let loginPath = cachedLoginPath {
            candidates.append(contentsOf: loginPath.split(separator: ":").map(String.init))
        }
        if let existingPath {
            candidates.append(contentsOf: existingPath.split(separator: ":").map(String.init))
        }
        candidates.append(contentsOf: ["/usr/bin", "/bin", "/usr/sbin", "/sbin"])

        var seen = Set<String>()
        var result: [String] = []
        for entry in candidates where !entry.isEmpty {
            if seen.insert(entry).inserted {
                result.append(entry)
            }
        }
        return result.joined(separator: ":")
    }

    private static func resolveLoginZshPath() -> String? {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/zsh")
        process.arguments = ["-l", "-c", "printf '%s' \"$PATH\""]

        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = FileHandle.nullDevice
        process.standardInput = FileHandle.nullDevice

        let semaphore = DispatchSemaphore(value: 0)
        process.terminationHandler = { _ in
            semaphore.signal()
        }

        do {
            try process.run()
        } catch {
            return nil
        }

        if semaphore.wait(timeout: .now() + 2.0) == .timedOut {
            process.terminate()
            return nil
        }

        guard process.terminationStatus == 0 else {
            return nil
        }

        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        let output = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines)
        return (output?.isEmpty == false) ? output : nil
    }
}

private struct NativeModalRequest: Codable {
    var kind: String?
    var url: String?
    var title: String?
}

private enum NativeModalRequestSync {
    static func fileURL() -> URL {
        let baseDir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Application Support", isDirectory: true)
        let appDir = baseDir.appendingPathComponent("sparklegit", isDirectory: true)
        try? FileManager.default.createDirectory(at: appDir, withIntermediateDirectories: true)
        return appDir.appendingPathComponent("native_modal_request.json", isDirectory: false)
    }
}

final class NativeSheetWindow: NSWindow {
    var onCancel: (() -> Void)?
    override func cancelOperation(_ sender: Any?) {
        if let onCancel { onCancel() } else { super.cancelOperation(sender) }
    }
}

private func readGitHubAccessTokenForNativeModal() -> String {
    let cfgURL = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".config/sparklegit/config.json", isDirectory: false)
    guard let data = try? Data(contentsOf: cfgURL),
          let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
          let gh = json["github"] as? [String: Any],
          let token = gh["access_token"] as? String else {
        return ""
    }
    return token.trimmingCharacters(in: .whitespacesAndNewlines)
}

@MainActor
final class NativeImageSheetController: NSWindowController, NSWindowDelegate, WKNavigationDelegate {
    private let urlString: String
    private let titleText: String
    private let onClose: () -> Void
    private var imageView: NSImageView!
    private var spinner: NSProgressIndicator!
    private var errorLabel: NSTextField!
    private var task: URLSessionDataTask?
    private var imageLoader: WKWebView?
    private var loadTimeoutTimer: Timer?
    private lazy var imageSession: URLSession = {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 15
        cfg.timeoutIntervalForResource = 25
        cfg.httpAdditionalHeaders = ["User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"]
        return URLSession(configuration: cfg)
    }()

    init(urlString: String, title: String, onClose: @escaping () -> Void) {
        self.urlString = urlString
        self.titleText = title
        self.onClose = onClose
        let window = NativeSheetWindow(contentRect: NSRect(x: 0, y: 0, width: 920, height: 680),
                              styleMask: [.titled, .miniaturizable, .resizable],
                              backing: .buffered, defer: false)
        window.title = title.isEmpty ? "Image Preview" : "Image Preview · \(title)"
        window.minSize = NSSize(width: 360, height: 280)
        window.isReleasedWhenClosed = false
        window.backgroundColor = NSColor(srgbRed: 17/255, green: 19/255, blue: 24/255, alpha: 1)
        super.init(window: window)
        window.delegate = self
        buildUI(in: window)
        (window as? NativeSheetWindow)?.onCancel = { [weak self] in self?.closePreview(nil) }
        fetchImage()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError() }

    private func buildUI(in window: NSWindow) {
        let root = NSView()
        root.translatesAutoresizingMaskIntoConstraints = false
        window.contentView = root

        let header = NSView()
        header.translatesAutoresizingMaskIntoConstraints = false
        root.addSubview(header)

        let titleLabel = NSTextField(labelWithString: titleText.isEmpty ? "Image Preview" : titleText)
        titleLabel.font = NSFont.systemFont(ofSize: 13, weight: .semibold)
        titleLabel.textColor = .white
        titleLabel.lineBreakMode = .byTruncatingMiddle
        titleLabel.translatesAutoresizingMaskIntoConstraints = false
        header.addSubview(titleLabel)

        let urlLabel = NSTextField(labelWithString: urlString)
        urlLabel.font = NSFont.systemFont(ofSize: 11)
        urlLabel.textColor = NSColor(white: 0.6, alpha: 1)
        urlLabel.lineBreakMode = .byTruncatingMiddle
        urlLabel.translatesAutoresizingMaskIntoConstraints = false
        header.addSubview(urlLabel)

        let openBtn = NSButton(image: NSImage(systemSymbolName: "safari", accessibilityDescription: "Open in Browser") ?? NSImage(), target: self, action: #selector(openInBrowser(_:)))
        openBtn.bezelStyle = .texturedRounded
        openBtn.isBordered = false
        openBtn.toolTip = "Open in Browser"

        let copyBtn = NSButton(image: NSImage(systemSymbolName: "doc.on.doc", accessibilityDescription: "Copy URL") ?? NSImage(), target: self, action: #selector(copyURL(_:)))
        copyBtn.bezelStyle = .texturedRounded
        copyBtn.isBordered = false
        copyBtn.toolTip = "Copy URL"

        let closeBtn = NSButton(image: NSImage(systemSymbolName: "xmark.circle.fill", accessibilityDescription: "Close") ?? NSImage(), target: self, action: #selector(closePreview(_:)))
        closeBtn.bezelStyle = .texturedRounded
        closeBtn.isBordered = false
        closeBtn.toolTip = "Close (Esc)"

        let buttons = NSStackView(views: [openBtn, copyBtn, closeBtn])
        buttons.orientation = .horizontal
        buttons.spacing = 6
        buttons.translatesAutoresizingMaskIntoConstraints = false
        header.addSubview(buttons)

        let sep = NSBox()
        sep.boxType = .separator
        sep.translatesAutoresizingMaskIntoConstraints = false
        root.addSubview(sep)

        imageView = NSImageView()
        imageView.imageScaling = .scaleProportionallyUpOrDown
        imageView.imageAlignment = .alignCenter
        imageView.translatesAutoresizingMaskIntoConstraints = false
        root.addSubview(imageView)

        spinner = NSProgressIndicator()
        spinner.style = .spinning
        spinner.isIndeterminate = true
        spinner.translatesAutoresizingMaskIntoConstraints = false
        spinner.startAnimation(nil)
        root.addSubview(spinner)

        errorLabel = NSTextField(labelWithString: "")
        errorLabel.textColor = NSColor(white: 0.75, alpha: 1)
        errorLabel.alignment = .center
        errorLabel.maximumNumberOfLines = 4
        errorLabel.lineBreakMode = .byWordWrapping
        errorLabel.isHidden = true
        errorLabel.translatesAutoresizingMaskIntoConstraints = false
        root.addSubview(errorLabel)

        NSLayoutConstraint.activate([
            header.topAnchor.constraint(equalTo: root.topAnchor),
            header.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            header.trailingAnchor.constraint(equalTo: root.trailingAnchor),
            header.heightAnchor.constraint(equalToConstant: 50),

            titleLabel.topAnchor.constraint(equalTo: header.topAnchor, constant: 7),
            titleLabel.leadingAnchor.constraint(equalTo: header.leadingAnchor, constant: 14),
            titleLabel.trailingAnchor.constraint(lessThanOrEqualTo: buttons.leadingAnchor, constant: -10),

            urlLabel.topAnchor.constraint(equalTo: titleLabel.bottomAnchor, constant: 1),
            urlLabel.leadingAnchor.constraint(equalTo: titleLabel.leadingAnchor),
            urlLabel.trailingAnchor.constraint(lessThanOrEqualTo: buttons.leadingAnchor, constant: -10),

            buttons.trailingAnchor.constraint(equalTo: header.trailingAnchor, constant: -12),
            buttons.centerYAnchor.constraint(equalTo: header.centerYAnchor),

            sep.topAnchor.constraint(equalTo: header.bottomAnchor),
            sep.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            sep.trailingAnchor.constraint(equalTo: root.trailingAnchor),

            imageView.topAnchor.constraint(equalTo: sep.bottomAnchor, constant: 8),
            imageView.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 8),
            imageView.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -8),
            imageView.bottomAnchor.constraint(equalTo: root.bottomAnchor, constant: -8),

            spinner.centerXAnchor.constraint(equalTo: root.centerXAnchor),
            spinner.centerYAnchor.constraint(equalTo: root.centerYAnchor),

            errorLabel.centerXAnchor.constraint(equalTo: root.centerXAnchor),
            errorLabel.centerYAnchor.constraint(equalTo: root.centerYAnchor),
            errorLabel.leadingAnchor.constraint(greaterThanOrEqualTo: root.leadingAnchor, constant: 32),
            errorLabel.trailingAnchor.constraint(lessThanOrEqualTo: root.trailingAnchor, constant: -32),
        ])
    }

    private func fetchImage() {
        guard let url = URL(string: urlString), let sch = url.scheme?.lowercased(), sch == "http" || sch == "https" else {
            showError("Unsupported image URL")
            return
        }
        startSpinner()
        let token = readGitHubAccessTokenForNativeModal()
        var req = URLRequest(url: url)
        req.timeoutInterval = 15
        req.setValue("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15", forHTTPHeaderField: "User-Agent")
        // For github.com/user-attachments/assets/<id> the API bearer token works (HTTP 200).
        // For private-user-images.githubusercontent.com signed URLs, send the token
        // too in case the host accepts it; otherwise fall back to WebKit.
        if !token.isEmpty, let host = url.host?.lowercased(),
           host == "github.com" || host.hasSuffix(".github.com") || host.hasSuffix("githubusercontent.com") {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        task = imageSession.dataTask(with: req) { [weak self] data, response, error in
            DispatchQueue.main.async {
                guard let self else { return }
                if let http = response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
                    self.loadWithWebViewFallback(url: url, status: http.statusCode)
                    return
                }
                if let error {
                    self.loadWithWebViewFallback(url: url, status: 0, error: error)
                    return
                }
                guard let data, let image = NSImage(data: data), image.isValid else {
                    self.loadWithWebViewFallback(url: url, status: 0, error: nil)
                    return
                }
                self.stopSpinner()
                self.errorLabel.isHidden = true
                self.imageView.image = image
            }
        }
        loadTimeoutTimer?.invalidate()
        loadTimeoutTimer = Timer.scheduledTimer(withTimeInterval: 20, repeats: false) { [weak self] _ in
            Task { @MainActor in
                guard let self, !self.spinner.isHidden else { return }
                self.stopSpinner()
                self.showError("Image request timed out")
            }
        }
        if let t = loadTimeoutTimer { RunLoop.main.add(t, forMode: .common) }
        task?.resume()
    }

    private func startSpinner() {
        spinner.isHidden = false
        spinner.startAnimation(nil)
        errorLabel.isHidden = true
    }

    private func stopSpinner() {
        loadTimeoutTimer?.invalidate()
        loadTimeoutTimer = nil
        spinner.stopAnimation(nil)
        spinner.isHidden = true
    }

    private func loadWithWebViewFallback(url: URL, status: Int, error: Error? = nil) {
        // Load the image inside a tiny HTML document using the shared WebKit
        // data store (so cookies from an in-app GitHub sign-in are applied).
        // Top-level navigation to an image URL can be interrupted by WebKit
        // (WebKitErrorDomain 102), whereas the <img> subresource path is reliable.
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        config.defaultWebpagePreferences.allowsContentJavaScript = true
        let loader = WKWebView(frame: NSRect(x: 0, y: 0, width: 1200, height: 880), configuration: config)
        loader.navigationDelegate = self
        self.imageLoader = loader
        loadTimeoutTimer?.invalidate()
        loadTimeoutTimer = Timer.scheduledTimer(withTimeInterval: 20, repeats: false) { [weak self] _ in
            Task { @MainActor in
                guard let self, !self.spinner.isHidden else { return }
                self.stopSpinner()
                self.showError("Image request timed out")
            }
        }
        if let t = loadTimeoutTimer { RunLoop.main.add(t, forMode: .common) }
        let escaped = url.absoluteString
            .replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "\"", with: "&quot;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
        let html = """
        <!doctype html><html><head><meta charset="utf-8"><style>
        html,body{margin:0;width:100%;height:100%;background:#111318;overflow:hidden}
        img{width:100%;height:100%;object-fit:contain;display:block}
        </style></head><body><img id="img" src="\(escaped)"></body></html>
        """
        loader.loadHTMLString(html, baseURL: url.deletingLastPathComponent())
    }

    private func showError(_ msg: String) {
        stopSpinner()
        errorLabel.stringValue = msg
        errorLabel.isHidden = false
    }

    @objc private func openInBrowser(_ sender: Any?) { if let u = URL(string: urlString) { NSWorkspace.shared.open(u) } }
    @objc private func copyURL(_ sender: Any?) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(urlString, forType: .string)
    }
    @objc private func closePreview(_ sender: Any?) {
        guard let w = window else { return }
        if let p = w.sheetParent {
            p.endSheet(w)
        } else {
            w.close()
        }
    }
    func windowShouldClose(_ sender: NSWindow) -> Bool {
        if let parent = sender.sheetParent {
            parent.endSheet(sender)
        } else {
            sender.close()
        }
        return false
    }

    func windowWillClose(_ notification: Notification) {
        loadTimeoutTimer?.invalidate()
        loadTimeoutTimer = nil
        task?.cancel()
        imageLoader?.stopLoading()
        onClose()
    }

    // MARK: WKNavigationDelegate (image fallback loader)

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        webView.evaluateJavaScript("(function(){var i=document.getElementById('img');return i ? (i.complete && i.naturalWidth > 0) : (document.images.length > 0 && document.images[0].naturalWidth > 0);})()") { [weak self, weak webView] result, _ in
            DispatchQueue.main.async {
                guard let self, let webView else { return }
                if let ok = result as? Bool, !ok {
                    self.showError("Failed to load image (HTTP 404 or blocked). If this is a private GitHub attachment, open the in-app browser, click 'GitHub Sign In', then reopen the image.")
                    return
                }
                let cfg = WKSnapshotConfiguration()
                cfg.rect = CGRect(x: 0, y: 0, width: 1200, height: 880)
                webView.takeSnapshot(with: cfg) { [weak self] image, error in
                    DispatchQueue.main.async {
                        guard let self else { return }
                        self.stopSpinner()
                        if let image {
                            self.imageView.image = image
                        } else {
                            self.showError("Failed to load image: \(error?.localizedDescription ?? "unknown error")")
                        }
                    }
                }
            }
        }
    }
    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        let ns = error as NSError
        if ns.domain == NSURLErrorDomain && ns.code == NSURLErrorCancelled { return }
        showError("Failed to load image: \(error.localizedDescription). If this is a private GitHub attachment, open the in-app browser, click 'GitHub Sign In', then reopen the image.")
    }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        let ns = error as NSError
        if ns.domain == NSURLErrorDomain && ns.code == NSURLErrorCancelled { return }
        showError("Failed to load image: \(error.localizedDescription). If this is a private GitHub attachment, open the in-app browser, click 'GitHub Sign In', then reopen the image.")
    }
}

private var activeNativeSheets: [NSWindowController] = []

private func normalizedNativeModalURL(_ raw: String) -> String {
    var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    // Markdown/HTML bodies sometimes contain &amp; in attachment URLs.
    s = s.replacingOccurrences(of: "&amp;", with: "&")
    if s.hasPrefix("<") && s.hasSuffix(">") && s.count > 2 {
        s = String(s.dropFirst().dropLast())
    }
    return s
}

@MainActor
private func presentNativeModal(request: NativeModalRequest, parentWindow: NSWindow?) {
    let url = normalizedNativeModalURL(request.url ?? "")
    guard !url.isEmpty else { return }
    let title = request.title ?? ""
    // Never start a second sheet transition while one is already attached: AppKit
    // can deadlock if endSheet + beginSheet happen in the same run-loop turn.
    if let parentWindow, parentWindow.attachedSheet != nil {
        return
    }
    if let prev = activeNativeSheets.last, let w = prev.window, w.isVisible, w.sheetParent == nil {
        w.close()
    }
    guard request.kind == "image" else {
        if let u = URL(string: url) { NSWorkspace.shared.open(u) }
        return
    }
    let c = NativeImageSheetController(urlString: url, title: title) {}
    activeNativeSheets.append(c)
    if let parentWindow, let sheetWindow = c.window {
        parentWindow.beginSheet(sheetWindow) { [weak parentWindow] _ in
            activeNativeSheets.removeAll { $0 === c }
            parentWindow?.makeFirstResponder(parentWindow?.contentView)
        }
    } else {
        c.showWindow(nil)
    }
}

final class SparkleWindow: NSWindow {
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if super.performKeyEquivalent(with: event) {
            return true
        }
        let flags = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
        if flags == .command, event.charactersIgnoringModifiers == "=" {
            return NSApp.sendAction(#selector(AppDelegate.increaseFontSize(_:)), to: nil, from: self)
        }
        return false
    }
}

@MainActor
final class SparkleGitWindowController: NSWindowController, LocalProcessTerminalViewDelegate, NSWindowDelegate {
    private let terminalView: LocalProcessTerminalView
    private let targetDirectory: String
    private let defaultTitle: String
    private let onClose: (SparkleGitWindowController) -> Void
    private let onProcessExit: (SparkleGitWindowController) -> Void
    private var processExited = false
    private var isClosing = false
    private var lastSyncedBackgroundColor: NSColor?

    init(
        directory: String,
        onClose: @escaping (SparkleGitWindowController) -> Void,
        onProcessExit: @escaping (SparkleGitWindowController) -> Void
    ) {
        self.targetDirectory = directory
        self.defaultTitle = Self.makeWindowTitle(for: directory)
        self.onClose = onClose
        self.onProcessExit = onProcessExit

        let contentRect = NSRect(x: 0, y: 0, width: 1280, height: 820)
        let window = SparkleWindow(
            contentRect: contentRect,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        window.title = defaultTitle
        window.minSize = NSSize(width: 680, height: 440)
        window.appearance = NSAppearance(named: .darkAqua)
        window.backgroundColor = ThemeColor.background
        window.titlebarAppearsTransparent = true
        window.isReleasedWhenClosed = false
        window.setFrameAutosaveName("SparkleGitMainWindow")
        if !window.setFrameUsingName("SparkleGitMainWindow") {
            window.center()
        }

        let terminal = LocalProcessTerminalView(frame: contentRect)
        terminal.autoresizingMask = [.width, .height]
        let initialFont = resolveTerminalFont(size: savedFontSize())
        terminal.font = initialFont
        terminal.fallbackFonts = resolveFallbackFonts(for: initialFont)
        terminal.nativeBackgroundColor = ThemeColor.background
        terminal.nativeForegroundColor = ThemeColor.foreground
        terminal.optionAsMetaKey = true
        self.terminalView = terminal

        window.contentView = terminal
        super.init(window: window)

        self.lastSyncedBackgroundColor = ThemeColor.background.usingColorSpace(.sRGB)

        window.delegate = self
        terminal.processDelegate = self
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    func sendShortcut(_ bytes: [UInt8]) {
        guard !processExited else { return }
        terminalView.process.send(data: bytes[...])
    }

    func launchAndShow() {
        showWindow(nil)
        window?.makeKeyAndOrderFront(nil)
        window?.makeFirstResponder(terminalView)
        syncCellResizeIncrements(snapCurrentSize: false)
        DispatchQueue.main.async { [weak self] in
            self?.syncCellResizeIncrements(snapCurrentSize: true)
        }
        startSparkleGitProcess()
    }

    func updateFont(_ font: NSFont) {
        terminalView.font = font
        terminalView.fallbackFonts = resolveFallbackFonts(for: font)
        syncCellResizeIncrements(snapCurrentSize: true)
    }

    func syncCellResizeIncrements(snapCurrentSize: Bool) {
        guard let window else { return }
        let cellSize = currentCellSize()
        let cellWidth = max(1, cellSize.width)
        let cellHeight = max(1, cellSize.height)

        window.contentResizeIncrements = NSSize(width: cellWidth, height: cellHeight)

        guard snapCurrentSize, !window.styleMask.contains(.fullScreen) else {
            return
        }

        let currentContentSize = window.contentView?.bounds.size ?? window.contentLayoutRect.size
        guard currentContentSize.width > 0, currentContentSize.height > 0 else {
            return
        }

        let minContentSize = window.contentRect(forFrameRect: NSRect(origin: .zero, size: window.minSize)).size
        let minCols = max(1, Int(ceil(minContentSize.width / cellWidth)))
        let minRows = max(1, Int(ceil(minContentSize.height / cellHeight)))
        let targetCols = max(minCols, Int((currentContentSize.width / cellWidth).rounded()))
        let targetRows = max(minRows, Int((currentContentSize.height / cellHeight).rounded()))

        let snappedSize = NSSize(
            width: CGFloat(targetCols) * cellWidth,
            height: CGFloat(targetRows) * cellHeight
        )

        if abs(currentContentSize.width - snappedSize.width) > 0.5
            || abs(currentContentSize.height - snappedSize.height) > 0.5 {
            window.setContentSize(snappedSize)
        }
    }

    func syncWindowBackgroundIfNeeded() {
        guard let window,
              let currentColor = terminalView.nativeBackgroundColor.usingColorSpace(.sRGB) else {
            return
        }

        var red: CGFloat = 0
        var green: CGFloat = 0
        var blue: CGFloat = 0
        var alpha: CGFloat = 1
        currentColor.getRed(&red, green: &green, blue: &blue, alpha: &alpha)

        if let previous = lastSyncedBackgroundColor {
            var prevRed: CGFloat = 0
            var prevGreen: CGFloat = 0
            var prevBlue: CGFloat = 0
            var prevAlpha: CGFloat = 1
            previous.getRed(&prevRed, green: &prevGreen, blue: &prevBlue, alpha: &prevAlpha)
            let epsilon: CGFloat = 0.001
            if abs(red - prevRed) < epsilon
                && abs(green - prevGreen) < epsilon
                && abs(blue - prevBlue) < epsilon {
                return
            }
        }

        lastSyncedBackgroundColor = currentColor
        window.backgroundColor = currentColor

        let luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue
        let targetAppearanceName: NSAppearance.Name = luminance > 0.5 ? .aqua : .darkAqua
        if window.appearance?.name != targetAppearanceName {
            window.appearance = NSAppearance(named: targetAppearanceName)
        }
    }

    private func currentCellSize() -> NSSize {
        let dimensions = terminalView.terminalDimensions
        let optimalSize = terminalView.getOptimalFrameSize().size
        if dimensions.cols > 0, dimensions.rows > 0,
           optimalSize.width > 0, optimalSize.height > 0 {
            let cellWidth = optimalSize.width / CGFloat(dimensions.cols)
            let cellHeight = optimalSize.height / CGFloat(dimensions.rows)
            if cellWidth > 0, cellHeight > 0 {
                return NSSize(width: cellWidth, height: cellHeight)
            }
        }

        let font = terminalView.font
        let fallbackHeight = max(1, ceil(font.ascender - font.descender + font.leading))
        let measuredWidth = ("M" as NSString).size(withAttributes: [.font: font]).width
        let fallbackWidth = max(1, measuredWidth > 0 ? measuredWidth : font.pointSize * 0.6)
        return NSSize(width: fallbackWidth, height: fallbackHeight)
    }

    private func startSparkleGitProcess() {
        let skgPath = resolveSkgExecutablePath()
        guard let skgPath else {
            terminalView.feed(text: "\r\nError: Could not locate bundled skg binary inside SparkleGit.app.\r\n")
            return
        }

        let env = ShellEnvironmentBuilder.buildEnvironment()
        terminalView.startProcess(
            executable: skgPath,
            args: [],
            environment: env,
            execName: "skg",
            currentDirectory: targetDirectory
        )
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
            self?.syncWindowBackgroundIfNeeded()
        }
    }

    private func resolveSkgExecutablePath() -> String? {
        let bundled = Bundle.main.bundleURL
            .appendingPathComponent("Contents/MacOS/skg")
            .path
        if FileManager.default.isExecutableFile(atPath: bundled) {
            return bundled
        }

        if let sibling = Bundle.main.executableURL?
            .deletingLastPathComponent()
            .appendingPathComponent("skg")
            .path,
           FileManager.default.isExecutableFile(atPath: sibling) {
            return sibling
        }

        return nil
    }

    private static func makeWindowTitle(for directory: String) -> String {
        let homeDir = FileManager.default.homeDirectoryForCurrentUser.path
        let standardizedTarget = URL(fileURLWithPath: directory).standardized.path
        let standardizedHome = URL(fileURLWithPath: homeDir).standardized.path
        if standardizedTarget == standardizedHome {
            return "SparkleGit"
        }
        let folderName = URL(fileURLWithPath: directory).lastPathComponent
        return folderName.isEmpty ? "SparkleGit" : "SparkleGit · \(folderName)"
    }

    // MARK: - NSWindowDelegate

    func windowDidExitFullScreen(_ notification: Notification) {
        syncCellResizeIncrements(snapCurrentSize: false)
    }

    func windowWillClose(_ notification: Notification) {
        isClosing = true
        if !processExited {
            terminalView.terminate()
        }
        onClose(self)
    }

    // MARK: - LocalProcessTerminalViewDelegate

    func sizeChanged(source: LocalProcessTerminalView, newCols: Int, newRows: Int) {
        // SwiftTerm updates PTY dimensions internally via syncProcessWindowSizeIfNeeded.
    }

    func setTerminalTitle(source: LocalProcessTerminalView, title: String) {
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.window?.title = title.isEmpty ? "SparkleGit" : title
        }
    }

    func hostCurrentDirectoryUpdate(source: TerminalView, directory: String?) {
        // Keep window title under terminal/SparkleGit control unless needed later.
    }

    func notificationPosted(source: LocalProcessTerminalView, title: String, body: String) {
        // TUI asks the macOS wrapper to present native modals via OSC 777 notify:
        //   ESC ] 777 ; notify ; sparklegit:modal ; <request.json path> BEL
        if title == "sparklegit:modal" {
            DispatchQueue.main.async { [weak self] in
                self?.openNativeModal(requestPath: body.trimmingCharacters(in: .whitespacesAndNewlines))
            }
        }
    }

    private func openNativeModal(requestPath: String) {
        let path = requestPath.isEmpty ? NativeModalRequestSync.fileURL().path : requestPath
        guard let data = try? Data(contentsOf: URL(fileURLWithPath: path)),
              let req = try? JSONDecoder().decode(NativeModalRequest.self, from: data) else {
            return
        }
        presentNativeModal(request: req, parentWindow: window)
    }

    func processTerminated(source: TerminalView, exitCode: Int32?) {
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.processExited = true
            let wasUserClosing = self.isClosing
            if !wasUserClosing {
                self.window?.close()
                self.onProcessExit(self)
            }
        }
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var windowControllers: [SparkleGitWindowController] = []
    private var handledOpenURLs = false
    private var fontSyncTimer: Timer?
    private var lastFontFileModificationDate: Date?

    func application(_ sender: NSApplication, open urls: [URL]) {
        handledOpenURLs = true
        let directories = collectDirectories(from: urls)
        if directories.isEmpty {
            openWindow(in: homeDirectory())
        } else {
            for dir in directories {
                openWindow(in: dir)
            }
        }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        registerBundledFonts()
        NSFontManager.shared.target = self
        NSApp.setActivationPolicy(.regular)
        setupMainMenu()
        lastFontFileModificationDate = AppFontSync.writeCurrentFont()
        startFontSyncWatcher()

        DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) { [weak self] in
            guard let self, !self.handledOpenURLs, self.windowControllers.isEmpty else { return }
            self.openWindow(in: self.homeDirectory())
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        fontSyncTimer?.invalidate()
        fontSyncTimer = nil
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if windowControllers.isEmpty {
            openWindow(in: homeDirectory())
        } else if !flag {
            windowControllers.first?.window?.deminiaturize(nil)
            windowControllers.first?.window?.makeKeyAndOrderFront(nil)
        }
        return true
    }

    // MARK: - Menu Actions

    @objc func showAboutPanel(_ sender: Any?) {
        let paragraphStyle = NSMutableParagraphStyle()
        paragraphStyle.alignment = .center

        let credits = NSMutableAttributedString(
            string: "Lawnect Inc.",
            attributes: [
                .font: NSFont.systemFont(ofSize: NSFont.smallSystemFontSize),
                .paragraphStyle: paragraphStyle
            ]
        )
        if let url = URL(string: "https://inc.lawnect.com") {
            credits.addAttribute(.link, value: url, range: NSRange(location: 0, length: credits.length))
        }

        NSApp.orderFrontStandardAboutPanel(options: [
            .credits: credits
        ])
    }

    @objc func newWindow(_ sender: Any?) {
        openWindow(in: homeDirectory())
    }

    @objc func newTab(_ sender: Any?) {
        sendShortcut(TerminalShortcut.newTab)
    }

    @objc func closeTab(_ sender: Any?) {
        sendShortcut(TerminalShortcut.closeTab)
    }

    @objc func nextTab(_ sender: Any?) {
        sendShortcut(TerminalShortcut.nextTab)
    }

    @objc func previousTab(_ sender: Any?) {
        sendShortcut(TerminalShortcut.previousTab)
    }

    @objc func focusSearch(_ sender: Any?) {
        sendShortcut(TerminalShortcut.find)
    }

    @objc func refreshRepository(_ sender: Any?) {
        sendShortcut(TerminalShortcut.refresh)
    }

    @objc func toggleSidebar(_ sender: Any?) {
        sendShortcut(TerminalShortcut.toggleSidebar)
    }

    @objc func openSettings(_ sender: Any?) {
        sendShortcut(TerminalShortcut.settings)
    }

    private func sendShortcut(_ bytes: [UInt8]) {
        activeWindowController()?.sendShortcut(bytes)
    }

    @objc func openFolder(_ sender: Any?) {
        // Route ⌘O to the in-app Quick Launch picker so folders open as internal tabs
        // instead of spawning additional OS windows.
        sendShortcut(TerminalShortcut.newTab)
    }

    @objc func increaseFontSize(_ sender: Any?) {
        adjustFontSize(to: savedFontSize() + FontConfig.step)
    }

    @objc func decreaseFontSize(_ sender: Any?) {
        adjustFontSize(to: savedFontSize() - FontConfig.step)
    }

    @objc func resetFontSize(_ sender: Any?) {
        adjustFontSize(to: FontConfig.defaultSize)
    }

    @objc func changeFontDialog(_ sender: Any?) {
        let defaultFontName = defaultTerminalFontName()
        let alert = NSAlert()
        alert.messageText = "Change Font"
        alert.informativeText = "Enter a font family or PostScript name (leave blank for bundled \(defaultFontName)):"
        alert.alertStyle = .informational
        alert.addButton(withTitle: "Apply")
        alert.addButton(withTitle: "Font Panel...")
        alert.addButton(withTitle: "Cancel")

        let inputField = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        inputField.placeholderString = defaultFontName
        inputField.stringValue = savedFontName() ?? ""
        alert.accessoryView = inputField
        alert.window.initialFirstResponder = inputField

        NSApp.activate(ignoringOtherApps: true)
        let response = alert.runModal()

        switch response {
        case .alertFirstButtonReturn:
            let trimmed = inputField.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty {
                UserDefaults.standard.removeObject(forKey: DefaultsKey.fontName)
                applyAndSyncFontChange()
                return
            }

            guard lookupFont(named: trimmed, size: savedFontSize()) != nil else {
                let warning = NSAlert()
                warning.alertStyle = .warning
                warning.messageText = "Font Not Found"
                warning.informativeText = "Could not find a font matching \"\(trimmed)\"."
                warning.addButton(withTitle: "OK")
                warning.runModal()
                return
            }

            UserDefaults.standard.set(trimmed, forKey: DefaultsKey.fontName)
            applyAndSyncFontChange()

        case .alertSecondButtonReturn:
            let fontManager = NSFontManager.shared
            fontManager.target = self
            fontManager.setSelectedFont(resolveTerminalFont(size: savedFontSize()), isMultiple: false)
            fontManager.orderFrontFontPanel(self)

        default:
            break
        }
    }

    @objc func resetFont(_ sender: Any?) {
        UserDefaults.standard.removeObject(forKey: DefaultsKey.fontName)
        UserDefaults.standard.set(Double(FontConfig.defaultSize), forKey: DefaultsKey.fontSize)
        applyAndSyncFontChange()
    }

    @objc func changeFont(_ sender: Any?) {
        let fontManager = (sender as? NSFontManager) ?? NSFontManager.shared
        let currentFont = resolveTerminalFont(size: savedFontSize())
        let converted = fontManager.convert(currentFont)
        let clampedSize = clampFontSize(converted.pointSize)

        UserDefaults.standard.set(converted.fontName, forKey: DefaultsKey.fontName)
        UserDefaults.standard.set(Double(clampedSize), forKey: DefaultsKey.fontSize)
        applyAndSyncFontChange()
    }

    // MARK: - Helpers

    private func adjustFontSize(to rawSize: CGFloat) {
        let clamped = clampFontSize(rawSize)
        UserDefaults.standard.set(Double(clamped), forKey: DefaultsKey.fontSize)
        applyAndSyncFontChange()
    }

    private func applyAndSyncFontChange() {
        applyFontToAllWindows()
        lastFontFileModificationDate = AppFontSync.writeCurrentFont()
    }

    private func applyFontToAllWindows() {
        let font = resolveTerminalFont(size: savedFontSize())
        for controller in windowControllers {
            controller.updateFont(font)
        }
        NSFontManager.shared.setSelectedFont(font, isMultiple: false)
    }

    private func startFontSyncWatcher() {
        fontSyncTimer?.invalidate()
        let timer = Timer(
            timeInterval: FontConfig.syncPollInterval,
            target: self,
            selector: #selector(handleFontSyncTimer(_:)),
            userInfo: nil,
            repeats: true
        )
        RunLoop.main.add(timer, forMode: .common)
        fontSyncTimer = timer
    }

    @objc private func handleFontSyncTimer(_ timer: Timer) {
        pollAppFontSyncFile()
        for controller in windowControllers {
            controller.syncWindowBackgroundIfNeeded()
        }
    }

    private func pollAppFontSyncFile() {
        let url = AppFontSync.fileURL()
        guard let modDate = AppFontSync.modificationDate(for: url) else {
            return
        }
        if let lastMod = lastFontFileModificationDate, modDate == lastMod {
            return
        }
        lastFontFileModificationDate = modDate

        guard let data = try? Data(contentsOf: url),
              let payload = try? JSONDecoder().decode(AppFontSyncPayload.self, from: data) else {
            return
        }

        var didChange = false
        if let rawSize = payload.fontSize, rawSize > 0 {
            let clamped = clampFontSize(CGFloat(rawSize))
            UserDefaults.standard.set(Double(clamped), forKey: DefaultsKey.fontSize)
            didChange = true
        }

        if let rawName = payload.fontName {
            let trimmed = rawName.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty {
                UserDefaults.standard.removeObject(forKey: DefaultsKey.fontName)
                didChange = true
            } else if lookupFont(named: trimmed, size: savedFontSize()) != nil {
                UserDefaults.standard.set(trimmed, forKey: DefaultsKey.fontName)
                didChange = true
            }
        }

        if didChange {
            applyFontToAllWindows()
        }
    }

    private func makeWindowController(in directory: String) -> SparkleGitWindowController {
        SparkleGitWindowController(
            directory: directory,
            onClose: { [weak self] closed in
                self?.windowControllers.removeAll { $0 === closed }
            },
            onProcessExit: { [weak self] _ in
                guard let self else { return }
                if self.windowControllers.isEmpty {
                    NSApp.terminate(nil)
                }
            }
        )
    }

    private func openWindow(in directory: String) {
        let controller = makeWindowController(in: directory)
        windowControllers.append(controller)
        NSApp.activate(ignoringOtherApps: true)
        controller.launchAndShow()
    }

    private func activeWindowController() -> SparkleGitWindowController? {
        if let keyWindow = NSApp.keyWindow,
           let match = windowControllers.first(where: { $0.window === keyWindow }) {
            return match
        }
        if let mainWindow = NSApp.mainWindow,
           let match = windowControllers.first(where: { $0.window === mainWindow }) {
            return match
        }
        return windowControllers.first(where: { $0.window?.isKeyWindow == true })
    }

    private func homeDirectory() -> String {
        FileManager.default.homeDirectoryForCurrentUser.path
    }

    private func collectDirectories(from urls: [URL]) -> [String] {
        var result: [String] = []
        var seen = Set<String>()
        let fm = FileManager.default

        for url in urls where url.isFileURL {
            var isDir: ObjCBool = false
            let path = url.path
            guard fm.fileExists(atPath: path, isDirectory: &isDir) else { continue }
            let dirPath = isDir.boolValue ? path : url.deletingLastPathComponent().path
            if seen.insert(dirPath).inserted {
                result.append(dirPath)
            }
        }
        return result
    }

    private func addShortcutItem(
        to menu: NSMenu,
        title: String,
        action: Selector,
        keyEquivalent: String,
        modifiers: NSEvent.ModifierFlags = [.command],
        target: AnyObject? = nil
    ) {
        let item = NSMenuItem(title: title, action: action, keyEquivalent: keyEquivalent)
        item.keyEquivalentModifierMask = modifiers
        if let target {
            item.target = target
        }
        menu.addItem(item)
    }

    private func setupMainMenu() {
        let mainMenu = NSMenu()

        // SparkleGit menu
        let appMenuItem = NSMenuItem()
        mainMenu.addItem(appMenuItem)
        let appMenu = NSMenu()
        appMenuItem.submenu = appMenu

        appMenu.addItem(
            withTitle: "About SparkleGit",
            action: #selector(showAboutPanel(_:)),
            keyEquivalent: ""
        )
        appMenu.addItem(.separator())
        addShortcutItem(
            to: appMenu,
            title: "Settings…",
            action: #selector(openSettings(_:)),
            keyEquivalent: ",",
            target: self
        )
        appMenu.addItem(.separator())
        appMenu.addItem(
            withTitle: "Quit SparkleGit",
            action: #selector(NSApplication.terminate(_:)),
            keyEquivalent: "q"
        )

        // File menu
        let fileMenuItem = NSMenuItem()
        mainMenu.addItem(fileMenuItem)
        let fileMenu = NSMenu(title: "File")
        fileMenuItem.submenu = fileMenu

        addShortcutItem(
            to: fileMenu,
            title: "New Window",
            action: #selector(newWindow(_:)),
            keyEquivalent: "n",
            target: self
        )
        addShortcutItem(
            to: fileMenu,
            title: "New Tab",
            action: #selector(newTab(_:)),
            keyEquivalent: "t",
            target: self
        )
        addShortcutItem(
            to: fileMenu,
            title: "Open Folder…",
            action: #selector(openFolder(_:)),
            keyEquivalent: "o",
            target: self
        )
        fileMenu.addItem(.separator())
        addShortcutItem(
            to: fileMenu,
            title: "Close Tab",
            action: #selector(closeTab(_:)),
            keyEquivalent: "w",
            target: self
        )
        addShortcutItem(
            to: fileMenu,
            title: "Close Window",
            action: #selector(NSWindow.performClose(_:)),
            keyEquivalent: "w",
            modifiers: [.command, .shift]
        )

        // Edit menu
        let editMenuItem = NSMenuItem()
        mainMenu.addItem(editMenuItem)
        let editMenu = NSMenu(title: "Edit")
        editMenuItem.submenu = editMenu

        editMenu.addItem(
            withTitle: "Copy",
            action: #selector(NSText.copy(_:)),
            keyEquivalent: "c"
        )
        editMenu.addItem(
            withTitle: "Paste",
            action: #selector(NSText.paste(_:)),
            keyEquivalent: "v"
        )
        editMenu.addItem(
            withTitle: "Select All",
            action: #selector(NSText.selectAll(_:)),
            keyEquivalent: "a"
        )
        editMenu.addItem(.separator())
        addShortcutItem(
            to: editMenu,
            title: "Find…",
            action: #selector(focusSearch(_:)),
            keyEquivalent: "f",
            target: self
        )

        // View menu
        let viewMenuItem = NSMenuItem()
        mainMenu.addItem(viewMenuItem)
        let viewMenu = NSMenu(title: "View")
        viewMenuItem.submenu = viewMenu

        addShortcutItem(
            to: viewMenu,
            title: "Toggle Sidebar",
            action: #selector(toggleSidebar(_:)),
            keyEquivalent: "b",
            target: self
        )
        addShortcutItem(
            to: viewMenu,
            title: "Refresh",
            action: #selector(refreshRepository(_:)),
            keyEquivalent: "r",
            target: self
        )
        viewMenu.addItem(.separator())
        viewMenu.addItem(
            withTitle: "Increase Font Size",
            action: #selector(increaseFontSize(_:)),
            keyEquivalent: "+"
        )
        viewMenu.addItem(
            withTitle: "Decrease Font Size",
            action: #selector(decreaseFontSize(_:)),
            keyEquivalent: "-"
        )
        viewMenu.addItem(
            withTitle: "Actual Size",
            action: #selector(resetFontSize(_:)),
            keyEquivalent: "0"
        )
        viewMenu.addItem(.separator())
        viewMenu.addItem(
            withTitle: "Change Font...",
            action: #selector(changeFontDialog(_:)),
            keyEquivalent: ""
        )
        viewMenu.addItem(
            withTitle: "Reset Font",
            action: #selector(resetFont(_:)),
            keyEquivalent: ""
        )
        viewMenu.addItem(.separator())
        let fullScreenItem = NSMenuItem(
            title: "Toggle Full Screen",
            action: #selector(NSWindow.toggleFullScreen(_:)),
            keyEquivalent: "f"
        )
        fullScreenItem.keyEquivalentModifierMask = [.command, .control]
        viewMenu.addItem(fullScreenItem)

        // Window menu
        let windowMenuItem = NSMenuItem()
        mainMenu.addItem(windowMenuItem)
        let windowMenu = NSMenu(title: "Window")
        windowMenuItem.submenu = windowMenu

        windowMenu.addItem(
            withTitle: "Minimize",
            action: #selector(NSWindow.performMiniaturize(_:)),
            keyEquivalent: "m"
        )
        windowMenu.addItem(
            withTitle: "Zoom",
            action: #selector(NSWindow.performZoom(_:)),
            keyEquivalent: ""
        )
        windowMenu.addItem(.separator())
        addShortcutItem(
            to: windowMenu,
            title: "Next Tab",
            action: #selector(nextTab(_:)),
            keyEquivalent: "]",
            modifiers: [.command, .shift],
            target: self
        )
        addShortcutItem(
            to: windowMenu,
            title: "Previous Tab",
            action: #selector(previousTab(_:)),
            keyEquivalent: "[",
            modifiers: [.command, .shift],
            target: self
        )

        NSApp.mainMenu = mainMenu
        NSApp.windowsMenu = windowMenu
    }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    let delegate = AppDelegate()
    app.delegate = delegate
    app.run()
}
