# SparkleGit

macOS / Linux용 모던 Git & GitHub TUI 클라이언트 ([Bubble Tea](https://github.com/charmbracelet/bubbletea) 기반).

## 주요 기능

- **모던 Git TUI 레이아웃 (키보드 + 마우스 완벽 지원)**
  - **시작 화면 (Welcome Launcher)**: 대형 ANSI Shadow 아스키 로고, `↺ 마지막 창 복원`, 개발 기본 폴더(`~/Developer.localized`, `~/Developer`, `~/Projects` 등) 자동 스캔, `날짜순 ↓/↑` · `이름순 ↑/↓` 정렬 드롭다운, 우클릭 `★ 상단 고정(Pin)`, 직전 세션 열린 탭 `● 열림` 뱃지, 인터랙티브 폴더 브라우저
  - **상단 툴바 & 연결형 레포 탭 바**: `◧` 사이드바 토글, `⌘ 열기`, `↓ Fetch │ ↙ Pull │ ↗ Push` 세그먼트 그룹, 가운데 저장소·브랜치(` main`)·GitHub 열기(`↗`), `⚙ 설정`, 연결형 둥근 탭 + 호버 `×` 닫기(Confirm)
  - **사이드바 ` Git │  파일` 세그먼트**:
    - `Git` 모드: `전체 커밋`, `로컬 변경사항`, `Pull Requests`, `이슈` + 실선 3구획 분할(`브랜치 │ 원격` + `+` 버튼, `태그 │ 스태시 │ 서브모듈`, 높이 드래그 조절, 독립 스크롤) + 하단 고정 커밋 검색창
    - `파일` 모드: 트리뷰 파일 탐색기(``/``, 연결 가이드선, 확장자 컬러 아이콘) + 우측 전체 영역 줄번호 코드/인라인 이미지 미리보기
  - **커밋 그래프 & 상세 패널**:
    - 연속 컬러 라인 그래프 + 미푸시 커밋 `↑` 표시 + 원격 전용 커밋 연한 표시 + 스마트 인라인/2줄 태그(`+N ▾` 드롭다운) + 20,000+ 커밋 O(1) 고속 스크롤
    - 커밋 더블클릭 → 체크아웃 Confirm 모달, 우클릭 플로팅 컨텍스트 메뉴
    - 우측(또는 하단) 상세 패널: `커밋` · `변경된 파일` (계층형 트리) · `파일 트리` + 더블클릭 **대형 Side-by-Side Diff 다이얼로그**
  - **로컬 변경사항 & AI 커밋 자동작성**:
    - 상단 `변경됨 │ 스테이지됨` 세그먼트 + `작업 Diff` (수직 드래그 리사이즈), 하단 풀폭 커밋 메시지 작성창 (`☐ 직전 커밋 수정` 자동 불러오기, `◫ 스태시`, `[✕ 비우기][✦ 자동작성][✓ 커밋]`)
    - **로컬 AI 에이전트 연동**: `claude` (`-p --tools ""`), `codex` (`exec`), `agy` (`-p`), `opencode` (`run`) 자동 감지 + 에이전트별 모델 목록 자동 조회(`--model`) — 버튼을 눌렀을 때만 실행
  - **안전장치 (Confirm 모달)**: 체크아웃, Discard, 브랜치/스태시 삭제, Stash Pop, Pull, Push(일반/태그만/포스 `--force-with-lease` 옵션 모달), Amend, 탭 닫기, `Ctrl+C` 종료까지 모든 침습적 작업 보호
- **GitHub 연동 (1클릭 로그인 + API)**
  - **빠른 로그인**: `⚡ GitHub CLI (gh)` 1클릭 토큰 가져오기 / `🔑 Personal Access Token` 바로 붙여넣기 / `OAuth Device Flow` 탭
  - `github.com` 호스트 스코핑 `GIT_ASKPASS` HTTPS 자동 인증, 내 저장소 검색·클론, Pull Requests & Issues 조회/생성, 마크다운 이미지 링크 & 터미널 TrueColor Half-Block(`▀`) 인라인 이미지 렌더링, 커밋 CI Check 상태 표시
- **테마 · 레이아웃 · 39개 언어 i18n**
  - 내장 7종 테마(`sparkle-dark`, `sparkle-light`, `catppuccin-mocha`, `tokyo-night`, `dracula`, `nord`, `gruvbox-dark`) + `~/.config/sparklegit/themes/*.json` 커스텀 테마 + 투명 배경 모드(`--transparent`/`--opaque`)
  - **세로 분할(기본) / 가로 분할** 실시간 전환 (`⚙ 설정`)
  - **39개 주요 언어** (중국어 간체/번체, 한국어, 일본어, 힌디어, 아랍어, 스와힐리어·암하라어·하우사어 등 아프리카 언어, 인도네시아어·베트남어·태국어·미얀마어·크메르어 등 동남아 언어, 유럽/아메리카 주요 언어) + OS 로케일 자동 감지

## 빌드 및 실행

```bash
# 빌드
make build

# 실행
./bin/sparklegit
./bin/sparklegit /path/to/repo
./bin/sparklegit --welcome

# 테마 / 투명도 / 언어 지정
./bin/sparklegit --theme catppuccin-mocha
./bin/sparklegit --opaque --theme sparkle-light
./bin/sparklegit --lang ko
./bin/sparklegit --list-themes
```

## 테스트

```bash
go vet ./...
go test -race ./...
```

## 라이선스

[MIT License](./LICENSE) © Lawnect Inc.
