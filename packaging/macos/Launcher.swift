import Cocoa

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var handledOpenURLs = false

    func application(_ sender: NSApplication, open urls: [URL]) {
        handledOpenURLs = true
        let directories = collectDirectories(from: urls)
        if directories.isEmpty {
            launchInTerminal(targetDir: FileManager.default.homeDirectoryForCurrentUser.path)
        } else {
            for dir in directories {
                launchInTerminal(targetDir: dir)
            }
        }
        NSApp.terminate(nil)
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) { [weak self] in
            guard let self, !self.handledOpenURLs else { return }
            let homeDir = FileManager.default.homeDirectoryForCurrentUser.path
            self.launchInTerminal(targetDir: homeDir)
            NSApp.terminate(nil)
        }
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

    private func launchInTerminal(targetDir: String) {
        let skgPath = Bundle.main.bundleURL
            .appendingPathComponent("Contents/MacOS/skg")
            .path

        guard FileManager.default.isExecutableFile(atPath: skgPath) else {
            return
        }

        let scriptURL = URL(fileURLWithPath: NSTemporaryDirectory())
            .appendingPathComponent("sparklegit-launch-\(UUID().uuidString).command")
        let scriptPath = scriptURL.path

        let scriptContent = """
        #!/bin/zsh
        unset NO_COLOR
        export TERM="xterm-256color"
        export COLORTERM="truecolor"
        export PATH="$HOME/.local/bin:/opt/homebrew/bin:/usr/local/bin:$PATH"
        rm -f '\(shellSingleQuoteEscape(scriptPath))'
        cd '\(shellSingleQuoteEscape(targetDir))' || exit 1
        exec '\(shellSingleQuoteEscape(skgPath))'
        """

        do {
            try scriptContent.write(to: scriptURL, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: scriptPath)
        } catch {
            return
        }

        let (appPath, args) = resolveTerminalCommand(scriptPath: scriptPath)
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/open")
        process.arguments = args

        do {
            try process.run()
            process.waitUntilExit()
        } catch {
            try? FileManager.default.removeItem(atPath: scriptPath)
            _ = appPath
        }
    }

    private func resolveTerminalCommand(scriptPath: String) -> (String, [String]) {
        let preferred = UserDefaults.standard.string(forKey: "preferredTerminal")?.lowercased()

        if let preferred {
            switch preferred {
            case "ghostty":
                if let ghostty = findApp(named: "Ghostty.app") {
                    return (ghostty, ["-na", ghostty, "--args", "-e", "/bin/zsh", "-l", scriptPath])
                }
            case "iterm", "iterm2":
                if let iterm = findApp(named: "iTerm.app") {
                    return (iterm, ["-a", iterm, scriptPath])
                }
            case "terminal":
                let terminal = "/System/Applications/Utilities/Terminal.app"
                return (terminal, ["-a", terminal, scriptPath])
            default:
                break
            }
        }

        if let ghostty = findApp(named: "Ghostty.app") {
            return (ghostty, ["-na", ghostty, "--args", "-e", "/bin/zsh", "-l", scriptPath])
        }
        if let iterm = findApp(named: "iTerm.app") {
            return (iterm, ["-a", iterm, scriptPath])
        }

        let terminal = "/System/Applications/Utilities/Terminal.app"
        return (terminal, ["-a", terminal, scriptPath])
    }

    private func findApp(named appName: String) -> String? {
        let fm = FileManager.default
        let candidates = [
            "/Applications/\(appName)",
            fm.homeDirectoryForCurrentUser.appendingPathComponent("Applications/\(appName)").path
        ]
        return candidates.first { fm.fileExists(atPath: $0) }
    }

    private func shellSingleQuoteEscape(_ value: String) -> String {
        value.replacingOccurrences(of: "'", with: "'\\''")
    }
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.run()
