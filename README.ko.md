<div align="center">

<img src="docs/icon.png" alt="SparkleGit 아이콘" width="112" />

<h1>SparkleGit</h1>

<p><em>통합 AI 어시스턴트, TrueColor 구문 강조, 완벽한 마우스 + 키보드 제어를 갖춘 빠르고 모던한 Git &amp; GitHub TUI 클라이언트입니다.</em></p>

<p><a href="README.md">English</a> · <strong>한국어</strong></p>

<p>
  <img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.24+" />
  <img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="License: MIT" />
  <img src="https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-lightgrey?style=flat-square&logo=apple&logoColor=white" alt="Platform: macOS | Linux" />
  <img src="https://img.shields.io/badge/Themes-10%20Built--in-a855f7?style=flat-square" alt="Themes: 10 Built-in" />
  <img src="https://img.shields.io/badge/Languages-39-22c55e?style=flat-square" alt="Languages: 39" />
  <img src="https://img.shields.io/badge/Zero%20CGo-Pure%20Go-06b6d4?style=flat-square" alt="Zero CGo" />
</p>

</div>

**변경 사항을 확인하고 커밋한 뒤 이슈까지 정리하려고 Git GUI, 브라우저 탭, CLI 도구를 번갈아 오가느라 지치셨나요?** SparkleGit은 Git 기록과 Diff, GitHub 이슈/PR, AI 어시스턴트를 하나의 빠른 터미널 창에 모아줍니다 — 어시스턴트는 지금 보고 있는 화면을 그대로 이해합니다.

- **커밋 기록을 한눈에:** 20,000개 이상의 커밋에서도 끊김 없는 O(1) 캐시 커밋 그래프와 멀티 브랜치 히스토리, 나란히 보는 Side-by-Side Diff 뷰어.
- **앱 전환 없이 작업을 끝까지:** 스테이지·커밋, 브랜치 생성, Fetch/Pull/Push, 250개 이상 언어 구문 강조와 함께 GitHub 이슈·PR을 상태(Planning Status) 전환·인라인 이미지 미리보기까지 한 곳에서 처리.
- **맥락을 아는 AI에게 바로 질문:** Claude Code, Codex, Antigravity, OpenCode의 실시간 응답을 현재 화면·파일 컨텍스트와 안전한 일괄 승인 모드로 사용.
- **내 방식대로:** 101종 테마, 39개 언어, 투명 배경, 완전한 마우스 + 키보드 조작 — CLI(`skg`) 또는 서명된 macOS 앱으로.

<br />

<div align="center">
  <img src="docs/screenshots/hero-dark.png" alt="SparkleGit 메인 작업 공간" width="100%" />
</div>

---

## ⚡ 빠른 시작

<p align="center">
  <a href="https://github.com/lawnect/sparklegit/releases/latest">
    <img src="https://img.shields.io/badge/macOS_앱_다운로드-SparkleGit.dmg-2563EB?style=for-the-badge&logo=apple&logoColor=white" alt="macOS 앱 다운로드 (SparkleGit.dmg)" height="42" />
  </a>
</p>
<p align="center"><sub>Universal (Apple Silicon + Intel) · macOS 13+ · Apple 서명 및 공증 완료 · Nerd Font 기본 내장</sub></p>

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

> macOS(Apple Silicon/Intel **Apple Developer ID 서명 및 공증 완료**)와 Linux(amd64/arm64)용 `skg`를 SHA-256 검증 후 `~/.local/bin`에 자동 설치합니다. Git 폴더 안에서 `skg`를 실행하면 해당 저장소로 바로 열리며, 일반 폴더에서는 시작 화면이 열립니다.

---

## ✨ 주요 기능

- **⚡ 초고속 커밋 그래프**
  - **20,000개 이상의 커밋** 환경에서도 지연 없이 부드럽게 동작하는 **O(1) 캐시 스크롤**.
  - 멀티 브랜치 연속 컬러 라인 그래프, 미푸시(`↑`) 및 원격 전용(`↓`) 표시, 스마트 인라인/접이식 태그, 태그 디레퍼런스 기반 **CI 상태 뱃지** 제공.
  - 4개 탭으로 구성된 커밋 상세 패널(`커밋`, 계층형 `변경된 파일` 트리, `파일 트리` 미리보기 모달, Check Runs + `/status` 폴백 기반 `CI`)과 대형 **Side-by-Side Diff** 모달 지원.

- **🤖 통합 AI 어시스턴트**
  - **Claude Code**, **Codex**, **Antigravity (`agy`)**, **OpenCode**를 통한 실시간 **NDJSON 스트리밍** 및 네이티브 CLI 세션 이어하기(`--resume`, `--conversation`, `exec resume`, `--session`) 지원.
  - 현재 보고 있는 커밋, Diff, 이슈, PR, 열려 있는 파일을 자동으로 전달하는 **실시간 화면 및 파일 컨텍스트 주입**.
  - 통합 일괄 승인 카드(`[Reject All] [Run All]`)를 제공하는 **안전 승인 모드(Safe Approval Mode)**, `Auto-run` 토글, 탭 전환 시에도 끊기지 않는 **저장소별 백그라운드 실행** — 그리고 로컬 변경사항의 원클릭 AI 커밋 메시지 자동 작성(`✦ 자동작성`) 기능까지 내장.

- **🐙 내장형 GitHub 워크플로우**
  - **`gh` CLI 원클릭 토큰 가져오기**, **Personal Access Token**, **OAuth Device Flow** 로그인 지원.
  - GFM 파이프 테이블 렌더링, 인라인 스레드 댓글 작성기, 상태 전환, 라벨 필터, CI 상태를 지원하는 **이슈** 및 **Pull Request** 통합 관리.
  - 마크다운 이미지와 저장소 이미지 에셋을 터미널 안에서 바로 확인하는 **TrueColor Half-Block(`▀`) 인라인 이미지 미리보기**.

- **🎨 Pure-Go 구문 강조 & 파일 탐색기**
  - [`chroma/v2`](https://github.com/alecthomas/chroma) 기반 **250개 이상의 언어** 구문 강조를 파일 탐색기, 커밋 파일 트리 미리보기, 마크다운 코드 블록 전체에 적용.
  - **`rg`** (미설치 시 **`git grep`** 자동 폴백) 기반의 초고속 본문 및 파일명 검색 — **정규식(Regex)**, **대소문자 구분(Case)**, **숨김 파일(Hidden)** 옵션 지원.

- **🌍 테마, 39개 언어 & 보안**
  - **101종 내장 테마**(`Busan Dongnae Dark` / `Light`, `Busan Sajik Dark` / `Light`, `Busan Gwangalli Dark` / `Light`, `Yangsan Dark` / `Light`, `Ulsan Dark` / `Light`, `Seoul Gwanak Dark` / `Light`, `Seoul Bongcheon Dark` / `Light` 등 한국 37개 지역 다크/라이트 페어 74종과 `Sparkle Dark`, `Sparkle Light`, `Catppuccin`, `Dracula`, `Nord`, `Gruvbox` 등), 사용자 정의 JSON 테마, 실시간 **투명/불투명 배경** 전환 지원.
  - OS 로케일 자동 감지 기반 **39개 언어 i18n**, 세로/가로 분할 레이아웃 실시간 전환, 모든 침습적 Git 작업에 대한 확인 모달 보호.
  - 기기 바인딩 **AES-256-GCM 암호화 로컬 캐시** 및 `github.com` 전용 **호스트 스코핑 `GIT_ASKPASS`** 적용.

---

## 📸 스크린샷 갤러리

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/screenshots/assistant-issues.png" alt="AI 어시스턴트 및 GitHub 이슈" width="100%" />
      <p align="center"><strong>AI 어시스턴트 &amp; GitHub 이슈</strong><br /><sub>실시간 NDJSON 스트리밍, 안전 승인 통합 일괄 카드(<code>[Reject All] [Run All]</code>), GFM 이슈 스레드를 나란히 표시합니다.</sub></p>
    </td>
    <td width="50%" valign="top">
      <img src="docs/screenshots/changes-mist.png" alt="Sparkle Mist 테마의 로컬 변경사항" width="100%" />
      <p align="center"><strong>로컬 변경사항 (Sparkle Mist)</strong><br /><sub>스테이지됨/변경됨 폴더 트리, 크기 조절 가능한 작업 Diff, Amend 자동 불러오기, AI 커밋 작성창을 제공합니다.</sub></p>
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <img src="docs/screenshots/welcome.png" alt="SparkleGit 시작 화면" width="88%" />
      <p align="center"><strong>시작 화면 (Welcome Launcher)</strong><br /><sub>ANSI Shadow 로고, 직전 세션 복원, 빠른 열기/클론 액션, 상단 고정 저장소, 로컬 저장소 자동 스캐너를 지원합니다.</sub></p>
    </td>
  </tr>
</table>

---

## 🚀 설치 및 빠른 시작

### 설치 (macOS & Linux)

**Homebrew (macOS & Linux):**

```bash
# Homebrew (CLI)
brew install lawnect/tap/sparklegit

# Homebrew (macOS App)
brew install --cask lawnect/tap/sparklegit
```

**설치 스크립트 (`curl | bash`):**

```bash
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | bash
```

OS와 아키텍처에 맞는 최신 릴리스 아카이브를 다운로드하고 SHA-256 체크섬을 검증한 뒤 `~/.local/bin`에 `skg`(`sparklegit` 심볼릭 링크 포함)를 설치합니다. macOS 바이너리는 **Apple Developer ID 서명 및 공증(Notarized)** 이 완료되어 있습니다.

<details>
<summary>설치 스크립트 옵션 (버전 지정 또는 설치 경로 변경)</summary>

```bash
# 특정 릴리스 버전 설치
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | VERSION=v0.1.0 bash

# 사용자 지정 경로에 설치
curl -fsSL https://raw.githubusercontent.com/lawnect/sparklegit/main/install.sh | INSTALL_DIR=/usr/local/bin bash
```

</details>

### Herdr 플러그인

[Herdr](https://herdr.dev/plugins) TUI 마켓플레이스를 통해 Herdr 안에서 바로 SparkleGit을 설치하고 실행할 수 있습니다:

```bash
herdr plugin install lawnect/sparklegit
```

설치 후 SparkleGit 플러그인을 열면 현재 Herdr 워크스페이스 저장소에서 `skg`가 오버레이 페인(overlay pane)으로 바로 실행됩니다.

### 대안: 소스에서 빌드 / `go install`

**Go 1.24+** 와 **Git**만 있으면 됩니다. C 컴파일러나 CGo 의존성이 전혀 필요하지 않습니다.

```bash
git clone https://github.com/lawnect/sparklegit.git
cd sparklegit
make build
./bin/sparklegit
```

기본 CLI 명령어인 `skg`를 `~/.local/bin/skg`에 설치하려면(`sparklegit` 심볼릭 링크 함께 생성) 아래 명령어를 실행하세요:

```bash
make install
# 또는 $GOBIN에 직접 설치: go install ./cmd/sparklegit
```

### 실행 및 주요 CLI 플래그

```bash
# 현재 디렉터리(또는 지정한 저장소 경로) 열기
skg
skg /path/to/repo

# 시작 화면(Welcome Launcher)으로 바로 실행
skg --welcome

# 세션의 테마, 배경 투명도, UI 언어 지정
skg --theme sparkle-mist
skg --opaque --theme sparkle-mist
skg --transparent --theme busan-gwangalli
skg --lang ko

# 사용 가능한 내장 및 사용자 정의 테마 목록 출력
skg --list-themes
```

> [!TIP]
> **권장 폰트:** 브랜치 아이콘, 파일 확장자 글리프, 깔끔한 박스 경계선을 위해 터미널에서 **JetBrainsMono Nerd Font** 또는 **D2Coding Nerd Font** 같은 **Nerd Font** 사용을 권장합니다.

---

## 🤖 AI 어시스턴트 설정

SparkleGit은 `PATH`에 설치된 지원 AI CLI를 자동으로 감지하며, 사용자가 직접 프롬프트를 전송하거나 `✦ 자동작성`을 클릭할 때만 실행됩니다.

| 에이전트 | CLI 바이너리 | 커밋 메시지 생성 | 채팅 스트리밍 &amp; 세션 재개 플래그 |
| :--- | :--- | :--- | :--- |
| **Claude Code** | `claude` | `claude -p --tools ""` | NDJSON 스트리밍 · `--resume <session>` |
| **Codex** | `codex` | `codex exec` | JSONL 스트리밍 · `exec resume <thread>` |
| **Antigravity** | `agy` | `agy -p` | NDJSON 스트리밍 · `--conversation <id>` |
| **OpenCode** | `opencode` | `opencode run` | JSON 스트리밍 · `--session <id>` |

### 안전 승인 모드 vs. Auto-run

- **안전 승인 모드 (기본값):** 도구가 읽기 전용/계획(Plan) 모드로 동작합니다. 어시스턴트가 셸 명령어나 파일 수정을 제안하면 통합 인라인 일괄 승인 카드(`[Reject All] [Run All]`)로 모아 보여주어 실행 전 안전하게 검토할 수 있습니다.
- **Auto-run 토글:** 신뢰하는 작업 흐름에서는 AI 어시스턴트 헤더의 `Auto-run`을 켜서 확인 카드 없이 바로 도구와 편집을 실행할 수 있습니다.
- **저장소별 백그라운드 실행:** 다른 저장소 탭으로 전환해도 진행 중인 스트림이 중단되지 않으며, 각 저장소가 독립적인 세션과 읽지 않음 표시를 유지합니다.

---

## 🎨 테마 및 39개 언어

### 내장 테마

| 테마 ID | 표시 이름 | 톤 |
| :--- | :--- | :--- |
| `sparkle-dark` | **Sparkle Dark** | 다크 *(기본값)* |
| `sparkle-light` | **Sparkle Light** | 라이트 |
| `sparkle-mist` | **Sparkle Mist** | 라이트 *(쿨 슬레이트)* |
| `sparkle-dusk` | **Sparkle Dusk** | 슬레이트 다크 |
| `sparkle-moss` | **Sparkle Moss** | 라이트 *(소프트 세이지)* |
| `catppuccin-mocha` | **Catppuccin Mocha** | 다크 |
| `busan-dongnae` / `busan-dongnae-light` | **Busan Dongnae Dark / Light** | 다크 / 라이트 |
| `busan-sajik` / `busan-sajik-light` | **Busan Sajik Dark / Light** | 다크 / 라이트 |
| `busan-gwangalli` / `busan-gwangalli-light` | **Busan Gwangalli Dark / Light** | 다크 / 라이트 |
| `seoul-gwanak` / `seoul-gwanak-light` | **Seoul Gwanak Dark / Light** | 다크 / 라이트 |
| `seoul-bongcheon` / `seoul-bongcheon-light` | **Seoul Bongcheon Dark / Light** | 다크 / 라이트 |
| `dracula` | **Dracula** | 다크 |
| `nord` | **Nord** | 다크 |
| `gruvbox-dark` | **Gruvbox Dark** | 다크 |

`~/.config/sparklegit/themes/*.json` 경로에 JSON 파일을 추가해 커스텀 테마를 만들 수 있으며, 언제든 `B` 키 또는 `--transparent` / `--opaque` 플래그로 터미널 투명 배경 모드를 전환할 수 있습니다.

### 39개 언어 (자동 감지)

`--lang auto`(기본값)로 OS 로케일을 자동 감지하거나 앱 내에서 `G` 키를 눌러 **39개 언어**를 실시간 전환할 수 있습니다 — 한국어(`ko`), 영어(`en`), 일본어(`ja`), 중국어 간체/번체(`zh-CN`, `zh-TW`), 스페인어, 포르투갈어, 프랑스어, 독일어, 러시아어, 힌디어, 아랍어, 인도네시아어, 베트남어, 태국어, 미얀마어, 크메르어, 라오어, 터키어, 이탈리아어, 폴란드어, 네덜란드어, 우크라이나어, 벵골어, 우르두어, 페르시아어, 필리핀어, 말레이어, 루마니아어, 그리스어, 체코어, 스웨덴어, 스와힐리어, 암하라어, 하우사어, 요루바어, 이그보어, 줄루어, 소말리어 지원.

---

## ⌨️ 키보드 및 마우스 단축키

SparkleGit은 탭 클릭, 분할 경계선 드래그, 커밋 그래프 및 Diff 독립 스크롤, 커밋/파일 더블클릭, 우클릭 컨텍스트 메뉴 등 **완벽한 마우스 조작**과 함께 전체 키보드 내비게이션을 지원합니다:

<details>
<summary><strong>전체 단축키 보기</strong></summary>

| 단축키 | 동작 |
| :--- | :--- |
| `W` | 시작 화면(Welcome Launcher) 열기 / 돌아가기 |
| `Ctrl+K` / `Ctrl+T` / `[+]` | 빠른 열기 / 폴더 탐색기 / GitHub 저장소 클론 (macOS 앱에서는 `⌘T`) |
| `Ctrl+B` / `\` | 사이드바 표시 / 숨김 토글 |
| `[` / `]` | 사이드바 너비 조절 (경계선 마우스 드래그 가능) |
| `e` | 사이드바 `Git` 모드 ↔ `파일` 탐색기 전환 |
| `A` | 통합 AI 어시스턴트 패널 열기 / 닫기 |
| `,` / `T` / `B` / `G` | 설정 / 테마 선택 / 투명 배경 토글 / 언어 선택 |
| `L` | GitHub 로그인 (`gh` CLI, PAT, OAuth Device Flow) / 계정 |
| `Tab` / `Shift+Tab` | 패널 포커스 순환 (`사이드바` → `메인` → `상세`) |
| `1` / `2` / `3` / `4` | 커밋 상세 탭 전환 (`커밋` / `변경된 파일` / `파일 트리` / `CI`) |
| `/` | 사이드바 커밋 검색 포커스 (`파일` 모드에서는 파일 검색) |
| `f` / `p` / `U` | Fetch / Pull / Push |
| `b` / `S` / `P` | 새 브랜치 생성 / 스태시 저장 / Pull Request 생성 |
| `o` / `r` | 브라우저에서 GitHub 열기 / 새로고침 |
| `Space` / `a` / `u` / `d` | 로컬 변경: 스테이지/해제 / 전체 스테이지 / 전체 해제 / 변경 폐기 |
| `Ctrl+S` / `Alt+A` / `Alt+G` | 커밋 실행 / Amend 토글 / AI 커밋 메시지 자동 생성 |
| `?` / `q` / `Ctrl+C` | 도움말 모달 / 종료 |

</details>

**macOS 앱 단축키:** `⌘N` 새 창 · `⌘T` 새 탭 · `⌘O` 새 탭에서 폴더 / 저장소 열기 · `⌘W` 탭 닫기 (마지막 탭을 닫으면 창 닫힘) · `⇧⌘W` 창 닫기 · `⇧⌘[` / `⇧⌘]` 이전 / 다음 탭 · `⌘B` 사이드바 토글 · `⌘F` 검색 · `⌘R` 새로고침 · `⌘,` 설정

---

## 🛠️ 개발 및 테스트

```bash
go vet ./...
go test -race ./...
```

---

## 🗑️ 제거

**Homebrew:**

```bash
brew uninstall lawnect/tap/sparklegit
brew uninstall --cask lawnect/tap/sparklegit
```

**CLI 스크립트 설치 제거 (macOS & Linux):**

```bash
rm -f ~/.local/bin/skg ~/.local/bin/sparklegit
# 로컬 설정 및 암호화 캐시까지 함께 삭제:
rm -rf ~/.config/sparklegit ~/.cache/sparklegit
```

**Herdr 플러그인:**

```bash
herdr plugin uninstall lawnect.sparklegit
```

---

## 📄 라이선스

[MIT License](LICENSE) © 2026 [Lawnect Inc.](https://inc.lawnect.com)
