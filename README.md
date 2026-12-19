<div align="center">

<img src="docs/icon.png" alt="SparkleGit Icon" width="112" />

<h1>SparkleGit</h1>

<p><em>A fast, modern Git &amp; GitHub TUI client with an integrated AI Assistant, TrueColor syntax highlighting, and full mouse + keyboard control.</em></p>

<p><strong>English</strong> · <a href="README.ko.md">한국어</a></p>

<p>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.24+" />
  <img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="License: MIT" />
  <img src="https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-lightgrey?style=flat-square&logo=apple&logoColor=white" alt="Platform: macOS | Linux" />
  <img src="https://img.shields.io/badge/Themes-10%20Built--in-a855f7?style=flat-square" alt="Themes: 10 Built-in" />
  <img src="https://img.shields.io/badge/Languages-39-22c55e?style=flat-square" alt="Languages: 39" />
  <img src="https://img.shields.io/badge/Zero%20CGo-Pure%20Go-06b6d4?style=flat-square" alt="Zero CGo" />
</p>

</div>

**Tired of bouncing between a Git GUI, browser tabs, and CLI tools just to review a change, commit it, and manage an issue?** SparkleGit puts your Git history, diffs, GitHub issues/PRs, and AI assistant in one fast terminal window — and the assistant already sees what you are looking at.

- **See your history clearly:** an O(1)-cached commit graph, multi-branch history, and a side-by-side diff viewer that stays smooth even with 20,000+ commits.
- **Finish the whole workflow in one place:** stage and commit changes, create branches, fetch/pull/push, browse files with 250+ language syntax highlighting, and manage GitHub issues and pull requests with planning statuses and inline image previews.
- **Ask an AI agent in context:** stream answers from Claude Code, Codex, Antigravity, or OpenCode with live screen and file context plus safe batch approval.
- **Make it yours:** 101 built-in themes, 39 languages, transparent background, and full mouse + keyboard control — as a CLI (`skg`) or a signed macOS app.

<br />

<div align="center">
  <img src="docs/screenshots/hero-dark.png" alt="SparkleGit Main Workspace" width="100%" />
</div>

---

## ⚡ Quick Start

<p align="center">
  <a href="https://github.com/lawnect/sparklegit/releases/latest">
    <img src="https://img.shields.io/badge/Download_for_macOS-SparkleGit.dmg-2563EB?style=for-the-badge&logo=apple&logoColor=white" alt="Download for macOS (SparkleGit.dmg)" height="42" />
  </a>
</p>
<p align="center"><sub>Universal (Apple Silicon + Intel) · macOS 13+ · Apple Signed &amp; Notarized · Built-in Nerd Font</sub></p>

```bash
# Homebrew (CLI)
brew install lawnect/tap/sparklegit

# Homebrew (macOS App)
brew install --cask lawnect/tap/sparklegit
```

```bash
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | bash
skg
```

> Installs `skg` (macOS Apple Silicon/Intel **Developer ID signed & notarized**, and Linux amd64/arm64) into `~/.local/bin` with SHA-256 verification. Run `skg` inside any Git folder to jump straight into that repository, or run anywhere to open the Welcome Launcher.

---

## ✨ Highlights

- **⚡ Blazing-Fast Commit Graph**
  - **O(1) cached scrolling** engineered and tested on **20,000+ commits** with zero lag.
  - Continuous multi-branch color graph, unpushed (`↑`) and remote-only (`↓`) indicators, smart inline/collapsible tags, and dereferenced tag **CI badges**.
  - 4-tab Commit Detail panel (`Commit`, hierarchical `Changed Files` tree, `File Tree` preview modal, and `CI` Check Runs with `/status` fallback) plus a large **Side-by-Side Diff** modal.

- **🤖 Integrated AI Assistant**
  - Real-time **NDJSON streaming** across **Claude Code**, **Codex**, **Antigravity (`agy`)**, and **OpenCode** with native CLI session resumption (`--resume`, `--conversation`, `exec resume`, `--session`).
  - Automatic **live screen & open-file context injection** so your assistant sees the commit, diff, issue, PR, or file you are looking at.
  - **Safe Approval Mode** with unified batch approval cards (`[Reject All] [Run All]`), an `Auto-run` toggle, and **per-repo background execution** — plus 1-click AI commit message generation (`✦ Auto-write`) in Local Changes.

- **🐙 GitHub Built Right In**
  - 1-click **`gh` CLI token import**, **Personal Access Token**, or **OAuth Device Flow** sign-in.
  - Browse, filter, create, and update **Issues** and **Pull Requests** with GitHub-Flavored Markdown (GFM) pipe tables, inline thread comment composer, state switching, label filters, and CI status.
  - Terminal **TrueColor half-block (`▀`) inline image previews** for Markdown images and repository assets.

- **🎨 Pure-Go Syntax Highlighting & File Explorer**
  - **250+ languages** highlighted in pure Go via [`chroma/v2`](https://github.com/alecthomas/chroma) across the File Explorer, Commit File Tree preview, and Markdown code blocks.
  - Instant content and filename search powered by **`rg`** (with automatic **`git grep`** fallback), supporting **Regex**, **Case-sensitive**, and **Hidden file** toggles.

- **🌍 Themes, 39 Languages & Security**
  - **101 built-in themes** (including 37 Korean regional Dark / Light pairs — 74 regional themes such as `Busan Dongnae Dark` / `Light`, `Busan Sajik Dark` / `Light`, `Busan Gwangalli Dark` / `Light`, `Yangsan Dark` / `Light`, `Ulsan Dark` / `Light`, `Seoul Gwanak Dark` / `Light`, and `Seoul Bongcheon Dark` / `Light`, alongside `Sparkle Dark`, `Sparkle Light`, `Catppuccin`, `Dracula`, `Nord`, and `Gruvbox`), custom JSON themes, and live **transparent / opaque** switching.
  - **39 built-in languages** with automatic OS locale detection, split-direction toggle (vertical / horizontal), and confirm modals protecting every destructive Git action.
  - **Machine-bound AES-256-GCM encrypted local cache** and **host-scoped `GIT_ASKPASS`** so credentials never leak outside `github.com`.

---

## 📸 Visual Gallery

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/screenshots/assistant-issues.png" alt="AI Assistant &amp; GitHub Issues" width="100%" />
      <p align="center"><strong>AI Assistant &amp; GitHub Issues</strong><br /><sub>Real-time NDJSON streaming, unified Safe Approval batch cards (<code>[Reject All] [Run All]</code>), and full GFM Issue threads side by side.</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/screenshots/changes-mist.png" alt="Local Changes in Sparkle Mist" width="100%" />
      <p align="center"><strong>Local Changes (Sparkle Mist)</strong><br /><sub>Staged &amp; unstaged folder tree, resizable Working Diff, Amend auto-load, and AI commit message composer.</sub></p>
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <img src="docs/screenshots/welcome.png" alt="SparkleGit Welcome Launcher" width="88%" />
      <p align="center"><strong>Welcome Launcher</strong><br /><sub>ANSI Shadow logo, session restore, quick clone/open actions, pinned repositories, and automatic local repo scanner.</sub></p>
    </td>
  </tr>
</table>

---

## 🚀 Installation & Quick Start

### Install (macOS & Linux)

**Homebrew (macOS & Linux):**

```bash
# Homebrew (CLI)
brew install lawnect/tap/sparklegit

# Homebrew (macOS App)
brew install --cask lawnect/tap/sparklegit
```

**Install script (`curl | bash`):**

```bash
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | bash
```

This downloads the latest release archive for your OS/architecture, verifies its SHA-256 checksum, and installs `skg` (along with a `sparklegit` symlink) into `~/.local/bin`. macOS binaries are **Apple Developer ID signed & notarized**.

<details>
<summary>Installer options (pin version or custom directory)</summary>

```bash
# Install a specific release version
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | VERSION=v0.1.0 bash

# Install to a custom directory
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | INSTALL_DIR=/usr/local/bin bash
```

</details>

### Herdr Plugin

Install and run SparkleGit inside [Herdr](https://herdr.dev/plugins) from the Herdr TUI Marketplace:

```bash
herdr plugin install lawnect/sparklegit
```

Once installed, opening the SparkleGit plugin launches `skg` as an overlay pane directly in your current Herdr workspace repository.

### Alternative: Build from Source / `go install`

Requires **Go 1.24+** and **Git**. No C compiler or CGo dependencies are needed.

```bash
git clone https://github.com/lawnect/sparklegit.git
cd sparklegit
make build
./bin/sparklegit
```

Or install the primary `skg` CLI to `~/.local/bin/skg` (along with a `sparklegit` symlink):

```bash
make install
# or install to $GOBIN via Go: go install ./cmd/sparklegit
```

### Usage & CLI Flags

```bash
# Open the current directory (or a specific repository path)
skg
skg /path/to/repo

# Start on the Welcome Launcher screen
skg --welcome

# Override theme, background opacity, or UI language for the session
skg --theme sparkle-mist
skg --opaque --theme sparkle-mist
skg --transparent --theme busan-gwangalli
skg --lang ko

# List all built-in and custom themes
skg --list-themes
```

> [!TIP]
> **Recommended Fonts:** For crisp branch icons, file-type glyphs, and box-drawing borders, use a **Nerd Font** in your terminal such as **JetBrainsMono Nerd Font** or **D2Coding Nerd Font**.

---

## 🤖 AI Assistant Configuration

SparkleGit automatically detects supported AI CLIs installed on your `PATH` and only runs them when you send a prompt or click `✦ Auto-write`.

| Agent | CLI Binary | Commit Generation | Chat Streaming &amp; Resume Flag |
| :--- | :--- | :--- | :--- |
| **Claude Code** | `claude` | `claude -p --tools ""` | NDJSON streaming · `--resume <session>` |
| **Codex** | `codex` | `codex exec` | JSONL streaming · `exec resume <thread>` |
| **Antigravity** | `agy` | `agy -p` | NDJSON streaming · `--conversation <id>` |
| **OpenCode** | `opencode` | `opencode run` | JSON streaming · `--session <id>` |

### Safe Approval Mode vs. Auto-run

- **Safe Approval Mode (Default):** Tools execute in read-only / plan mode. When the assistant proposes shell commands or edits, SparkleGit collects them into a unified inline batch card (`[Reject All] [Run All]`) so you can review and approve every action before execution.
- **Auto-run Toggle:** Switch `Auto-run` on inside the AI Assistant header when you want trusted workflows to run edits and tools automatically without confirmation cards.
- **Per-Repo Background Execution:** Switching repository tabs never interrupts an active stream — each repository keeps its own running session and unread indicator.

---

## 🎨 Themes & 39 Languages

### Built-in Themes

| Theme ID | Display Name | Tone |
| :--- | :--- | :--- |
| `sparkle-dark` | **Sparkle Dark** | Dark *(Default)* |
| `sparkle-light` | **Sparkle Light** | Light |
| `sparkle-mist` | **Sparkle Mist** | Light *(Cool Slate)* |
| `sparkle-dusk` | **Sparkle Dusk** | Slate Dark |
| `sparkle-moss` | **Sparkle Moss** | Light *(Soft Sage)* |
| `catppuccin-mocha` | **Catppuccin Mocha** | Dark |
| `busan-dongnae` / `busan-dongnae-light` | **Busan Dongnae Dark / Light** | Dark / Light |
| `busan-sajik` / `busan-sajik-light` | **Busan Sajik Dark / Light** | Dark / Light |
| `busan-gwangalli` / `busan-gwangalli-light` | **Busan Gwangalli Dark / Light** | Dark / Light |
| `seoul-gwanak` / `seoul-gwanak-light` | **Seoul Gwanak Dark / Light** | Dark / Light |
| `seoul-bongcheon` / `seoul-bongcheon-light` | **Seoul Bongcheon Dark / Light** | Dark / Light |
| `dracula` | **Dracula** | Dark |
| `nord` | **Nord** | Dark |
| `gruvbox-dark` | **Gruvbox Dark** | Dark |

Custom themes can be added as JSON files in `~/.config/sparklegit/themes/*.json`, and transparent terminal background mode can be toggled at any time with `B` or `--transparent` / `--opaque`.

### 39 Languages (Auto-Detected)

Set `--lang auto` (default) to match your OS locale automatically, or press `G` in the UI to switch live between **39 languages** — including English, Korean (`ko`), Japanese (`ja`), Simplified & Traditional Chinese (`zh-CN`, `zh-TW`), Spanish, Portuguese, French, German, Russian, Hindi, Arabic, Indonesian, Vietnamese, Thai, Burmese, Khmer, Lao, Turkish, Italian, Polish, Dutch, Ukrainian, Bengali, Urdu, Persian, Filipino, Malay, Romanian, Greek, Czech, Swedish, Swahili, Amharic, Hausa, Yoruba, Igbo, Zulu, and Somali.

---

## ⌨️ Keyboard & Mouse Reference

SparkleGit supports **full mouse interaction** — click tabs, drag pane dividers, scroll commit graphs and diffs independently, double-click commits or files, and right-click for floating context menus — alongside complete keyboard navigation:

<details>
<summary><strong>View all shortcuts</strong></summary>

| Key | Action |
| :--- | :--- |
| `W` | Open / return to the Welcome Launcher |
| `Ctrl+K` / `Ctrl+T` / `[+]` | Quick Launch / Folder Explorer / Clone from GitHub (`⌘T` in the macOS app) |
| `Ctrl+B` / `\` | Toggle Sidebar visibility |
| `[` / `]` | Resize Sidebar width (or drag the border with mouse) |
| `e` | Toggle Sidebar between `Git` and `Files` Explorer |
| `A` | Toggle integrated AI Assistant panel |
| `,` / `T` / `B` / `G` | Open Settings / Theme Picker / Toggle Transparent BG / Language Picker |
| `L` | GitHub Login (`gh` CLI, PAT, or OAuth Device Flow) / Account |
| `Tab` / `Shift+Tab` | Cycle panel focus (`Sidebar` → `Main` → `Detail`) |
| `1` / `2` / `3` / `4` | Switch Commit Detail tab (`Commit` / `Changed Files` / `File Tree` / `CI`) |
| `/` | Focus Commit search filter (or File Search in `Files` mode) |
| `f` / `p` / `U` | Fetch / Pull / Push |
| `b` / `S` / `P` | Create Branch / Save Stash / Create Pull Request |
| `o` / `r` | Open repository on GitHub in browser / Refresh |
| `Space` / `a` / `u` / `d` | Local Changes: Stage or Unstage / Stage All / Unstage All / Discard |
| `Ctrl+S` / `Alt+A` / `Alt+G` | Commit / Toggle Amend / Generate AI Commit Message |
| `?` / `q` / `Ctrl+C` | Help modal / Quit |

</details>

**macOS app shortcuts:** `⌘N` New Window · `⌘T` New Tab · `⌘O` Open Folder / Repository in a new tab · `⌘W` Close Tab (closes the window when closing the last tab) · `⇧⌘W` Close Window · `⇧⌘[` / `⇧⌘]` Previous / Next Tab · `⌘B` Toggle Sidebar · `⌘F` Find · `⌘R` Refresh · `⌘,` Settings

---

## 🛠️ Development & Testing

```bash
go vet ./...
go test -race ./...
```

---

## 🗑️ Uninstall

**Homebrew:**

```bash
brew uninstall lawnect/tap/sparklegit
brew uninstall --cask lawnect/tap/sparklegit
```

**CLI script install (macOS & Linux):**

```bash
rm -f ~/.local/bin/skg ~/.local/bin/sparklegit
# Optional: also remove local config & encrypted cache
rm -rf ~/.config/sparklegit ~/.cache/sparklegit
```

**Herdr Plugin:**

```bash
herdr plugin uninstall lawnect.sparklegit
```

---

## 📄 License

[MIT License](LICENSE) © 2026 [Lawnect Inc.](https://inc.lawnect.com)
