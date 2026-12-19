import AppKit
import CoreText
import Foundation
import SwiftTerm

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
        let panel = NSOpenPanel()
        panel.title = "Open Folder"
        panel.prompt = "Open"
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = true
        panel.directoryURL = URL(fileURLWithPath: homeDirectory(), isDirectory: true)

        NSApp.activate(ignoringOtherApps: true)
        guard panel.runModal() == .OK else { return }

        let directories = collectDirectories(from: panel.urls)
        for dir in directories {
            openWindow(in: dir)
        }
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
