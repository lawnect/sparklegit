package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/papership/sparklegit/internal/config"
)

// LangOption describes a selectable language entry in the Language Picker modal.
type LangOption struct {
	Code        string
	NativeName  string
	EnglishName string
}

// SupportedLanguages returns "auto" plus the 39 built-in languages.
func SupportedLanguages() []LangOption {
	return []LangOption{
		{Code: "auto", NativeName: "Auto (System)", EnglishName: "Auto (System)"},
		{Code: "en", NativeName: "English", EnglishName: "English"},
		{Code: "ko", NativeName: "한국어", EnglishName: "Korean"},
		{Code: "ja", NativeName: "日本語", EnglishName: "Japanese"},
		{Code: "zh-CN", NativeName: "简体中文", EnglishName: "Chinese (Simplified)"},
		{Code: "zh-TW", NativeName: "繁體中文", EnglishName: "Chinese (Traditional)"},
		{Code: "hi", NativeName: "Hindi", EnglishName: "Hindi"},
		{Code: "ar", NativeName: "Arabic", EnglishName: "Arabic"},
		{Code: "sw", NativeName: "Kiswahili", EnglishName: "Swahili"},
		{Code: "am", NativeName: "Amharic", EnglishName: "Amharic"},
		{Code: "ha", NativeName: "Hausa", EnglishName: "Hausa"},
		{Code: "yo", NativeName: "Yorùbá", EnglishName: "Yoruba"},
		{Code: "ig", NativeName: "Igbo", EnglishName: "Igbo"},
		{Code: "zu", NativeName: "isiZulu", EnglishName: "Zulu"},
		{Code: "so", NativeName: "Soomaali", EnglishName: "Somali"},
		{Code: "es", NativeName: "Español", EnglishName: "Spanish"},
		{Code: "pt", NativeName: "Português", EnglishName: "Portuguese"},
		{Code: "fr", NativeName: "Français", EnglishName: "French"},
		{Code: "de", NativeName: "Deutsch", EnglishName: "German"},
		{Code: "ru", NativeName: "Русский", EnglishName: "Russian"},
		{Code: "id", NativeName: "Bahasa Indonesia", EnglishName: "Indonesian"},
		{Code: "vi", NativeName: "Tiếng Việt", EnglishName: "Vietnamese"},
		{Code: "th", NativeName: "Thai", EnglishName: "Thai"},
		{Code: "my", NativeName: "Burmese", EnglishName: "Burmese"},
		{Code: "km", NativeName: "Khmer", EnglishName: "Khmer"},
		{Code: "lo", NativeName: "Lao", EnglishName: "Lao"},
		{Code: "tr", NativeName: "Türkçe", EnglishName: "Turkish"},
		{Code: "it", NativeName: "Italiano", EnglishName: "Italian"},
		{Code: "pl", NativeName: "Polski", EnglishName: "Polish"},
		{Code: "nl", NativeName: "Nederlands", EnglishName: "Dutch"},
		{Code: "uk", NativeName: "Українська", EnglishName: "Ukrainian"},
		{Code: "bn", NativeName: "Bengali", EnglishName: "Bengali"},
		{Code: "ur", NativeName: "Urdu", EnglishName: "Urdu"},
		{Code: "fa", NativeName: "Persian", EnglishName: "Persian"},
		{Code: "fil", NativeName: "Filipino", EnglishName: "Filipino"},
		{Code: "ms", NativeName: "Bahasa Melayu", EnglishName: "Malay"},
		{Code: "ro", NativeName: "Română", EnglishName: "Romanian"},
		{Code: "el", NativeName: "Ελληνικά", EnglishName: "Greek"},
		{Code: "cs", NativeName: "Čeština", EnglishName: "Czech"},
		{Code: "sv", NativeName: "Svenska", EnglishName: "Swedish"},
	}
}

// LangNativeName returns the display name for a language code.
func LangNativeName(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if c == "" || c == "auto" {
		resolved := config.ResolveLanguage("auto")
		if resolved == "" || strings.EqualFold(resolved, "auto") {
			resolved = "en"
		}
		return "Auto (" + LangNativeName(resolved) + ")"
	}
	for _, opt := range SupportedLanguages() {
		if strings.ToLower(opt.Code) == c {
			return opt.NativeName
		}
	}
	return "English"
}

// I18n holds all localized UI strings for SparkleGit.
type I18n struct {
	promptsLabels
	assistantLabels
	helpLabels
	authLabels
	welcomeLabels
	Lang string

	// Toolbar
	BtnQuick    string
	BtnFetch    string
	BtnPull     string
	BtnPush     string
	BtnStash    string
	BtnBranch   string
	BtnPRs      string
	BtnOpenGH   string
	BtnTheme    string
	BtnSettings string
	BtnLogin    string
	NoRepo      string

	// Sidebar
	SidebarTabGit   string
	SidebarTabFiles string
	LocalChanges    string
	AllCommits      string
	FileExplorer    string
	PullRequests    string
	Issues          string
	FilterPrompt    string
	SecBranches     string
	SecRemotes      string
	SecTags         string
	SecStashes      string
	SecSubmodules   string
	EmptyBranches   string
	EmptyRemotes    string
	EmptyTags       string
	EmptyStashes    string
	EmptySubmodule  string

	// Commits table
	ColGraphMsg string
	ColAuthor   string
	ColSHA      string
	ColDate     string
	NoCommits   string
	NoMatch     string

	// File Explorer
	FilesHeader   string
	FilesHint     string
	FilesEmpty    string
	FileBinaryMsg string
	FileDirHint   string

	// Local Changes
	ChangesHeader   string
	UnstagedChanges string
	StagedChanges   string
	SegUnstaged     string
	SegStaged       string
	WorkingClean    string
	CommitMsgTitle  string
	SubjectPlaceh   string
	BodyPlaceh      string
	AmendLabel      string
	CommitBtn       string
	ChangesTabHint  string

	// Detail panel
	TabCommit           string
	TabChangedFiles     string
	TabChanges          string
	TabFileTree         string
	SelectCommit        string
	DetailWorkingDiff   string
	DetailDiffPrefix    string
	DetailPreviewPrefix string
	SelectChangedFile   string
	MetaAuthor          string
	MetaDate            string
	MetaCommit          string
	MetaParents         string
	MetaChecks          string
	ChangedFiles        string
	ChangedFilesSummary string
	NoFiles             string
	NoDiff              string
	NoTreeFiles         string

	// Pull Requests
	PRHeader    string
	PRNoRemote  string
	PRNeedLogin string
	PRNone      string

	// Issues
	IssueHeader    string
	IssueNoRemote  string
	IssueNeedLogin string
	IssueNone      string
	SelectIssue    string
	MetaLabels     string
	MetaComments   string

	// Welcome Screen
	WelcomeSubtitle     string
	WelcomeQuickActions string
	WelcomeOpenLocal    string
	WelcomeOpenHint     string
	WelcomeBrowse       string
	WelcomeBrowseHint   string
	WelcomeCloneGH      string
	WelcomeCloneHint    string
	WelcomeInitHere     string
	WelcomeSignIn       string
	WelcomeSignInHint   string
	WelcomeAccount      string
	WelcomeSignedIn     string
	WelcomeNotSignedIn  string
	WelcomeTheme        string
	WelcomeTransparent  string
	WelcomeDevFolder    string
	WelcomeSetDevFolder string
	WelcomeWorkspaceHdr string
	WelcomeLanguage     string
	WelcomeQuit         string
	WelcomeQuitHint     string
	WelcomeRecent       string
	WelcomeNoRecent     string
	WelcomeNearby       string
	WelcomeNoNearby     string
	WelcomeActiveReturn string
	WelcomeBrowserTitle string
	WelcomeBrowserHint  string
	WelcomeNoSubdirs    string
	WelcomeFooterHints  string

	// Modals
	ModalGHTitle       string
	ModalGHSignedIn    string
	ModalGHSignOutHint string
	ModalGHCodePrompt  string
	ModalGHWaiting     string
	ModalGHOpenBrowser string
	ModalGHNoClientID  string
	ModalGHClientHint1 string
	ModalGHClientHint2 string
	ModalGHClientLabel string
	ModalGHClientEnter string

	ModalQLTitle       string
	ModalQLTabLocal    string
	ModalQLTabGitHub   string
	ModalQLLocalLabel  string
	ModalQLPathPlaceh  string
	ModalQLSearchLabel string
	ModalQLSearchPlh   string
	ModalQLDestPrefix  string
	ModalQLLoading     string
	ModalQLNoRepos     string
	ModalQLNeedLogin   string
	ModalQLLocalHints  string
	ModalQLGHHints     string

	ModalBranchTitle string
	ModalBranchLabel string
	ModalBranchHints string

	ModalPRTitle      string
	ModalPRHead       string
	ModalPRTitleLabel string
	ModalPRBaseLabel  string
	ModalPRBodyLabel  string
	ModalPRDraft      string
	ModalPRHints      string

	ModalIssueTitle      string
	ModalIssueTitleLabel string
	ModalIssueBodyLabel  string
	ModalIssueHints      string

	ModalStashTitle string
	ModalStashLabel string
	ModalStashHints string

	ModalThemeTitle  string
	ModalThemeCustom string
	ModalThemeHints  string

	ModalLangTitle string
	ModalLangHints string

	ModalHelpTitle string
	ModalHelpClose string

	// Shared modal buttons
	BtnClose   string
	BtnCreate  string
	BtnSave    string
	BtnApply   string
	BtnSignOut string
	BtnClone   string

	// Confirm modal
	ConfirmCancelBtn            string
	ConfirmConfirmBtn           string
	ConfirmHints                string
	ConfirmDiscardTitle         string
	ConfirmDiscardMsg           string
	ConfirmDeleteBranchTitle    string
	ConfirmDeleteBranchMsg      string
	ConfirmForceDeleteBranchMsg string
	ErrDeleteCurrentBranch      string
	ConfirmStashDropTitle       string
	ConfirmStashDropMsg         string
	ConfirmCheckoutTitle        string
	ConfirmCheckoutMsg          string
	ConfirmDirtyWarning         string
	ConfirmStashPopTitle        string
	ConfirmStashPopMsg          string
	ConfirmPullTitle            string
	ConfirmPullMsg              string
	ConfirmPushTitle            string
	ConfirmPushMsg              string
	ConfirmAmendTitle           string
	ConfirmAmendMsg             string
	ConfirmInitTitle            string
	ConfirmInitMsg              string
	ConfirmSignOutTitle         string
	ConfirmSignOutMsg           string
	ConfirmQuitTitle            string
	ConfirmQuitMsg              string
	StatusSignedOut             string

	// Push Modal
	PushModalTitle   string
	PushTargetLabel  string
	PushModeNormal   string
	PushModeTagsOnly string
	PushOptForce     string
	PushOptTags      string
	PushForceWarn    string

	// Context Menu
	CtxCloseTab       string
	CtxOpenRepoGH     string
	CtxCheckoutBranch string
	CtxCreateBranch   string
	CtxDeleteBranch   string
	CtxOpenGH         string
	CtxJumpToCommit   string
	CtxCheckoutTag    string
	CtxPopStash       string
	CtxDropStash      string
	CtxCopySHA        string
	CtxCreateBranchAt string
	CtxCheckoutCommit string
	CtxOpenCommitGH   string
	CtxStageFile      string
	CtxUnstageFile    string
	CtxDiscardChanges string

	ModalGHOpenSetup  string
	ModalGHStartLogin string
	ModalGHCopyCode   string
	ModalGHOpenDevice string
	StatusCopiedCode  string

	// Settings Modal
	ModalSettingsTitle        string
	SettingLayout             string
	SettingRandomTheme        string
	SettingShowWelcome        string
	SettingAutoUpdate         string
	SettingCheckNow           string
	SettingChecking           string
	SettingUpdateAction       string
	SettingUpdating           string
	SettingAutoFetch          string
	SettingAutoFetchOff       string
	SettingAutoFetchEvery     string
	SettingUpdateAvail        string
	SettingUpdateOpen         string
	SettingUpdateBrew         string
	SettingUpdateBrewRunning  string
	SettingUpdateDone         string
	SettingUpdateDoneNoVer    string
	StatusUpdatingBrew        string
	StatusUpdateComplete      string
	StatusUpdateCompleteNoVer string
	StatusUpToDate            string
	StatusUpdateCheckFailed   string
	BtnRestart                string
	TooltipRestart            string
	LayoutVertical            string
	LayoutHorizontal          string
	SettingGitHub             string
	SettingAIAgent            string
	ModalAgentTitle           string
	SettingAIModel            string
	ModalModelTitle           string
	ModelDefault              string
	ModelsLoading             string
	BtnAIGenerate             string
	AgentAuto                 string
	AgentOff                  string
	AgentInstalled            string
	AgentNotFound             string
	StatusAIGenerating        string
	StatusAIGenerated         string

	// Status bar
	StatusReady        string
	StatusHints        string
	StatusLoaded       string
	FooterCommits      string
	ListActionsHint    string
	OpenHint           string
	ComposerHint       string
	WelcomeBrowseHintR string
	MetaState          string
	MetaBranches       string
	StateOpen          string
	StateClosed        string
	StateDraft         string
	NoDescription      string
	LoadingImage       string
	ImagePreviewErr    string
	FileTruncated      string
	BtnImageLink       string
	HintImageLink      string
	NoThemes           string
	StatusFetching     string
	StatusPulling      string
	StatusPushing      string
	StatusOpening      string
	StatusCloning      string
	StatusCopiedSHA    string
	StatusOpenedURL    string
	StatusNotGitRepo   string
	StatusDevFolderSet string
	ErrCommitEmpty     string
	ErrPRTitleReq      string
	ErrIssueTitleReq   string
	ErrGHRemoteReq     string
}

// GetI18n resolves lang via config.ResolveLanguage and returns the matching catalog.
func GetI18n(lang string) I18n {
	m := languageMessages(config.ResolveLanguage(lang))
	m.promptsLabels = promptsTranslations[m.Lang]
	m.assistantLabels = assistantTranslations[m.Lang]
	m.helpLabels = helpTranslations[m.Lang]
	m.authLabels = authTranslations[m.Lang]
	m.welcomeLabels = welcomeTranslations[m.Lang]
	return m
}

func languageMessages(resolved string) I18n {
	switch resolved {
	case "ko":
		return koMessages()
	case "ja":
		return jaMessages()
	case "zh-CN":
		return zhCNMessages()
	case "zh-TW":
		return zhTWMessages()
	case "hi":
		return hiMessages()
	case "ar":
		return arMessages()
	case "sw":
		return swMessages()
	case "es":
		return esMessages()
	case "pt":
		return ptMessages()
	case "fr":
		return frMessages()
	case "de":
		return deMessages()
	case "ru":
		return ruMessages()
	case "id":
		return idMessages()
	case "vi":
		return viMessages()
	case "th":
		return thMessages()
	case "tr":
		return trMessages()
	case "it":
		return itMessages()
	case "pl":
		return plMessages()
	case "nl":
		return nlMessages()
	case "uk":
		return ukMessages()
	case "bn":
		return bnMessages()
	case "ur":
		return urMessages()
	case "fa":
		return faMessages()
	case "fil":
		return filMessages()
	case "ms":
		return msMessages()
	case "ro":
		return roMessages()
	case "el":
		return elMessages()
	case "cs":
		return csMessages()
	case "sv":
		return svMessages()
	case "am":
		return amMessages()
	case "ha":
		return haMessages()
	case "yo":
		return yoMessages()
	case "ig":
		return igMessages()
	case "zu":
		return zuMessages()
	case "so":
		return soMessages()
	case "my":
		return myMessages()
	case "km":
		return kmMessages()
	case "lo":
		return loMessages()
	default:
		return enMessages()
	}
}

func i18nEnglish() I18n {
	return enMessages()
}

func enMessages() I18n {
	return I18n{
		Lang: "en",

		BtnQuick:    "Open",
		BtnFetch:    "Fetch",
		BtnPull:     "Pull",
		BtnPush:     "Push",
		BtnStash:    "Stash",
		BtnBranch:   "Branch",
		BtnPRs:      "PRs",
		BtnOpenGH:   "GH",
		BtnTheme:    "Theme",
		BtnSettings: "Settings",
		BtnLogin:    "Sign In",
		NoRepo:      "No Repository",

		SidebarTabGit:   "Git",
		SidebarTabFiles: "Files",
		LocalChanges:    "Local Changes",
		AllCommits:      "All Commits",
		FileExplorer:    "Files",
		PullRequests:    "Pull Requests",
		Issues:          "Issues",
		FilterPrompt:    "Filter commits...",
		SecBranches:     "Branches",
		SecRemotes:      "Remotes",
		SecTags:         "Tags",
		SecStashes:      "Stashes",
		SecSubmodules:   "Submodules",
		EmptyBranches:   "No branches",
		EmptyRemotes:    "No remotes",
		EmptyTags:       "No tags",
		EmptyStashes:    "No stashes",
		EmptySubmodule:  "No submodules",

		ColGraphMsg: "Graph / Message",
		ColAuthor:   "Author",
		ColSHA:      "SHA",
		ColDate:     "Date",
		NoCommits:   "No commits found.",
		NoMatch:     "No commits matching %q.",

		FilesHeader:   "File Explorer",
		FilesHint:     "[Enter] Expand/Preview  [h/l] Fold/Unfold  [r] Refresh",
		FilesEmpty:    "No files in repository.",
		FileBinaryMsg: "(Binary file — preview unavailable)",
		FileDirHint:   "Select a file to preview its contents.",

		ChangesHeader:   "Local Changes (%d)   [Space] Stage  [a] All  [u] Unstage  [d] Discard  [Ctrl+S] Commit",
		UnstagedChanges: "Unstaged Changes (%d)",
		StagedChanges:   "Staged Changes (%d)",
		SegUnstaged:     "Unstaged (%d)",
		SegStaged:       "Staged (%d)",
		WorkingClean:    "Working tree is clean.",
		CommitMsgTitle:  "Commit Message",
		SubjectPlaceh:   "Commit summary (required)...",
		BodyPlaceh:      "Optional extended description...",
		AmendLabel:      "Amend (Alt+A)",
		CommitBtn:       "✓ Commit (Ctrl+S)",
		ChangesTabHint:  "Tab: Files / Subject / Body",

		TabCommit:           "Commit",
		TabChangedFiles:     "Changed Files",
		TabChanges:          "Changes",
		TabFileTree:         "File Tree",
		SelectCommit:        "Select a commit to inspect details.",
		DetailWorkingDiff:   "Working Diff",
		DetailDiffPrefix:    "Diff: ",
		DetailPreviewPrefix: "Preview: ",
		SelectChangedFile:   "Select a changed file to inspect diff.",
		MetaAuthor:          "Author:",
		MetaDate:            "Date:",
		MetaCommit:          "Commit:",
		MetaParents:         "Parents:",
		MetaChecks:          "Checks:",
		ChangedFiles:        "Changed Files (%d)  — Enter to view file diff",
		ChangedFilesSummary: "%d files changed",
		NoFiles:             "(no changed files)",
		NoDiff:              "(no diff to display)",
		NoTreeFiles:         "(no files in tree)",

		PRHeader:    "Pull Requests (%s) %s   [n] New PR  [o] Browser  [r] Refresh",
		PRNoRemote:  "No GitHub remote detected for this repository.",
		PRNeedLogin: "Sign in to GitHub (press L) to view and create Pull Requests.",
		PRNone:      "No pull requests found. Press 'n' to create one or 'r' to refresh.",

		IssueHeader:    "Issues (%s)",
		IssueNoRemote:  "No GitHub remote detected for this repository.",
		IssueNeedLogin: "Sign in to GitHub (press L) to view and create Issues.",
		IssueNone:      "No issues found. Press 'n' to create one or 'r' to refresh.",
		SelectIssue:    "Select an issue to inspect details.",
		MetaLabels:     "Labels:",
		MetaComments:   "Comments:",

		WelcomeSubtitle:     "Fast Git & GitHub Terminal Client",
		WelcomeQuickActions: "Quick Actions",
		WelcomeOpenLocal:    "Open Repository (Folder Browser)...",
		WelcomeOpenHint:     "Browse",
		WelcomeBrowse:       "Quick Launch / Path...",
		WelcomeBrowseHint:   "Ctrl+K",
		WelcomeCloneGH:      "Clone from GitHub...",
		WelcomeCloneHint:    "Remote",
		WelcomeInitHere:     "Initialize Git Repository Here",
		WelcomeSignIn:       "GitHub OAuth Sign In",
		WelcomeSignInHint:   "Device Flow",
		WelcomeAccount:      "GitHub Account (@%s)",
		WelcomeSignedIn:     "Signed in",
		WelcomeNotSignedIn:  "Not signed in",
		WelcomeTheme:        "Switch Theme",
		WelcomeTransparent:  "Transparent Background",
		WelcomeDevFolder:    "Set Dev Folder...",
		WelcomeSetDevFolder: "[s] Set Dev Folder",
		WelcomeWorkspaceHdr: "Dev Folder: %s (%d)",
		WelcomeLanguage:     "Language",
		WelcomeQuit:         "Quit",
		WelcomeQuitHint:     "Exit",
		WelcomeRecent:       "Recent Repositories",
		WelcomeNoRecent:     "  (no recent repositories yet)",
		WelcomeNearby:       "Nearby Repositories",
		WelcomeNoNearby:     "  (no nearby git repositories found)",
		WelcomeActiveReturn: "Active: %s  (Esc / W to return)",
		WelcomeBrowserTitle: "Folder Explorer: ",
		WelcomeBrowserHint:  "[Enter] Open/Enter  [Bksp] Up  [O] Open Here  [Esc] Back",
		WelcomeNoSubdirs:    "  (no subdirectories)",
		WelcomeFooterHints:  "↑/↓ Move   Tab Switch   Enter Open   T Theme   G Lang   ? Help ",

		ModalGHTitle:       "GitHub Account & OAuth Device Flow",
		ModalGHSignedIn:    "● Signed in to GitHub",
		ModalGHSignOutHint: "[d] Sign Out   [Esc] Close",
		ModalGHCodePrompt:  "Enter this one-time code on GitHub to authorize SparkleGit:",
		ModalGHWaiting:     "Waiting for GitHub authorization...",
		ModalGHOpenBrowser: "[o] Open Browser",
		ModalGHNoClientID:  "No GitHub OAuth App Client ID configured yet.",
		ModalGHClientHint1: "Create a free OAuth App at github.com/settings/developers",
		ModalGHClientHint2: "with 'Enable Device Flow' checked, or set SPARKLEGIT_GITHUB_CLIENT_ID.",
		ModalGHClientLabel: "Client ID:",
		ModalGHClientEnter: "[Enter] Save & Start Device Flow   [Esc] Cancel",

		ModalQLTitle:       "Open Repository / Clone from GitHub",
		ModalQLTabLocal:    "1. Folder Explorer",
		ModalQLTabGitHub:   "2. Clone from GitHub",
		ModalQLLocalLabel:  "Path (or browse folders below):",
		ModalQLPathPlaceh:  "/path/to/repo (optional — press Enter to open)",
		ModalQLSearchLabel: "Search GitHub Repositories:",
		ModalQLSearchPlh:   "Filter your GitHub repositories...",
		ModalQLDestPrefix:  "Clone destination: ",
		ModalQLLoading:     "Loading GitHub repositories...",
		ModalQLNoRepos:     "  (no matching repositories)",
		ModalQLNeedLogin:   "Sign in to GitHub first to browse and clone your repositories.",
		ModalQLLocalHints:  "[↑/↓] Browse  [Enter] Enter/Open  [Bksp] Up  [Ctrl+O] Open Here  [Tab] Clone",
		ModalQLGHHints:     "[Enter] Clone & Open   [↑/↓] Select   [Tab] Local   [Esc] Close",

		ModalBranchTitle: "Create New Branch",
		ModalBranchLabel: "Branch Name:",
		ModalBranchHints: "[Enter] Create & Checkout   [Esc] Cancel",

		ModalPRTitle:      "Create GitHub Pull Request",
		ModalPRHead:       "Head branch: %s",
		ModalPRTitleLabel: "Title:",
		ModalPRBaseLabel:  "Base Branch:",
		ModalPRBodyLabel:  "Description:",
		ModalPRDraft:      "Draft Pull Request (Ctrl+D)",
		ModalPRHints:      "[Tab] Next Field   [Ctrl+S] Create PR   [Esc] Cancel",

		ModalIssueTitle:      "Create GitHub Issue",
		ModalIssueTitleLabel: "Title:",
		ModalIssueBodyLabel:  "Description:",
		ModalIssueHints:      "[Tab] Next Field   [Ctrl+S] Create Issue   [Esc] Cancel",

		ModalStashTitle: "Stash Working Changes",
		ModalStashLabel: "Stash Message (optional):",
		ModalStashHints: "[Enter] Save Stash   [Esc] Cancel",

		ModalThemeTitle:  "Select Theme (Live Preview)",
		ModalThemeCustom: "Custom JSON themes: ",
		ModalThemeHints:  "[↑/↓] Preview   [B] Transparent   [Enter] Apply   [Esc] Revert",

		ModalLangTitle: "Select Language",
		ModalLangHints: "[↑/↓] Select   [Enter] Apply & Save   [Esc] Cancel",

		ModalHelpTitle: "SparkleGit — Keyboard & Mouse Shortcuts",
		ModalHelpClose: "Press [Esc] or [?] to close",

		BtnClose:   "Close",
		BtnCreate:  "Create",
		BtnSave:    "Save",
		BtnApply:   "Apply",
		BtnSignOut: "Sign Out",
		BtnClone:   "Clone",

		ConfirmCancelBtn:            "Cancel",
		ConfirmConfirmBtn:           "Confirm",
		ConfirmHints:                "[←/→/Tab] Select   [y/Enter] Confirm   [n/Esc] Cancel",
		ConfirmDiscardTitle:         "Discard Local Changes",
		ConfirmDiscardMsg:           "Permanently discard all uncommitted changes to:\n%s\n\nThis action cannot be undone.",
		ConfirmDeleteBranchTitle:    "Delete Branch",
		ConfirmDeleteBranchMsg:      "Delete local branch '%s'?\n\nThis removes the branch pointer from your repository.",
		ConfirmForceDeleteBranchMsg: "Force delete local branch '%s' (-D)?\n\nUnmerged commits on this branch may become unreachable.",
		ErrDeleteCurrentBranch:      "Cannot delete the currently checked-out branch.",
		ConfirmStashDropTitle:       "Drop Stash",
		ConfirmStashDropMsg:         "Permanently drop %s (%s)?\n\nThis stash entry will be lost and cannot be recovered.",
		ConfirmCheckoutTitle:        "Checkout Reference",
		ConfirmCheckoutMsg:          "Switch HEAD to '%s'?",
		ConfirmDirtyWarning:         "Warning: You have %d uncommitted local change(s) that may conflict or carry over.",
		ConfirmStashPopTitle:        "Pop Stash",
		ConfirmStashPopMsg:          "Apply and remove %s (%s)?\n\nIf changes overlap with your working tree, merge conflicts may occur.",
		ConfirmPullTitle:            "Pull from Remote",
		ConfirmPullMsg:              "Pull latest remote changes into '%s'?",
		ConfirmPushTitle:            "Push to Remote",
		ConfirmPushMsg:              "Push local commits on '%s' to the remote repository?",
		ConfirmAmendTitle:           "Amend Last Commit",
		ConfirmAmendMsg:             "Rewrite the most recent commit with your staged changes and message?\n\nAvoid amending commits already pushed to a shared remote.",
		ConfirmInitTitle:            "Initialize Git Repository",
		ConfirmInitMsg:              "Initialize a new Git repository in:\n%s",
		ConfirmSignOutTitle:         "Sign Out of GitHub",
		ConfirmSignOutMsg:           "Sign out of @%s and clear the saved GitHub OAuth token?",
		ConfirmQuitTitle:            "Quit SparkleGit",
		ConfirmQuitMsg:              "Quit SparkleGit?",
		StatusSignedOut:             "Signed out of GitHub",

		PushModalTitle:   "Push",
		PushTargetLabel:  "Target:",
		PushModeNormal:   "Normal Push",
		PushModeTagsOnly: "Push Tags Only (--tags)",
		PushOptForce:     "Force Push (--force-with-lease)",
		PushOptTags:      "Include Tags (--tags)",
		PushForceWarn:    "Force push rewrites remote history for this branch.",

		CtxCloseTab:       "Close Tab",
		CtxOpenRepoGH:     "Open Repo on GitHub",
		CtxCheckoutBranch: "Checkout %s",
		CtxCreateBranch:   "Create New Branch...",
		CtxDeleteBranch:   "Delete Branch",
		CtxOpenGH:         "Open on GitHub",
		CtxJumpToCommit:   "Jump to Commit",
		CtxCheckoutTag:    "Checkout Tag %s",
		CtxPopStash:       "Pop Stash",
		CtxDropStash:      "Drop Stash",
		CtxCopySHA:        "Copy Commit SHA",
		CtxCreateBranchAt: "Create Branch Here...",
		CtxCheckoutCommit: "Checkout Commit",
		CtxOpenCommitGH:   "Open Commit on GitHub",
		CtxStageFile:      "Stage File",
		CtxUnstageFile:    "Unstage File",
		CtxDiscardChanges: "Discard Changes",

		ModalGHOpenSetup:  "↗ Open GitHub OAuth App Setup",
		ModalGHStartLogin: "Start Sign In",
		ModalGHCopyCode:   "❐ Copy Code",
		ModalGHOpenDevice: "↗ Open Browser",
		StatusCopiedCode:  "Copied code: %s",

		ModalSettingsTitle:        "Settings",
		SettingLayout:             "Layout",
		SettingRandomTheme:        "Random Theme (Day/Night)",
		SettingShowWelcome:        "Show Welcome on Startup",
		SettingAutoUpdate:         "Auto-check Updates",
		SettingCheckNow:           "Check Now",
		SettingChecking:           "Checking…",
		SettingUpdateAction:       "Update",
		SettingUpdating:           "Updating…",
		SettingAutoFetch:          "Auto-Fetch",
		SettingAutoFetchOff:       "Off",
		SettingAutoFetchEvery:     "Every %dm",
		SettingUpdateAvail:        "Update available: %s",
		SettingUpdateOpen:         "Open ↗",
		SettingUpdateBrew:         "Update to %s (Homebrew)",
		SettingUpdateBrewRunning:  "Updating via Homebrew...",
		SettingUpdateDone:         "Updated to %s · Restart",
		SettingUpdateDoneNoVer:    "Update complete · Restart",
		StatusUpdatingBrew:        "Updating via Homebrew...",
		StatusUpdateComplete:      "✓ Updated to %s — click Restart",
		StatusUpdateCompleteNoVer: "✓ Update complete — click Restart",
		StatusUpToDate:            "✓ Up to date (%s)",
		StatusUpdateCheckFailed:   "Update check failed",
		BtnRestart:                "Restart",
		TooltipRestart:            "Restart SparkleGit to apply update",
		LayoutVertical:            "Vertical Split",
		LayoutHorizontal:          "Horizontal Split",
		SettingGitHub:             "GitHub Account",
		SettingAIAgent:            "AI Agent",
		ModalAgentTitle:           "AI Agent",
		SettingAIModel:            "AI Model",
		ModalModelTitle:           "AI Model",
		ModelDefault:              "Default",
		ModelsLoading:             "Loading models...",
		BtnAIGenerate:             "✦ Auto Write",
		AgentAuto:                 "Auto (First available)",
		AgentOff:                  "Off",
		AgentInstalled:            "installed",
		AgentNotFound:             "not installed",
		StatusAIGenerating:        "Generating commit message...",
		StatusAIGenerated:         "Generated commit message (%s)",

		StatusReady:        "Ready",
		StatusHints:        "Ctrl+K Open   W Home   T Theme   G Lang   ? Help   q Quit ",
		StatusLoaded:       "Loaded %s (%d commits, %d changes)",
		FooterCommits:      "%d commits",
		ListActionsHint:    "[n] New  [o] Open  [r] Refresh",
		OpenHint:           "[o] Open",
		ComposerHint:       "[Ctrl+S] Commit  [Alt+A] Amend  [S] Stash",
		WelcomeBrowseHintR: "[s] Dev · [Bksp] Up",
		MetaState:          "State:",
		MetaBranches:       "Branches:",
		StateOpen:          "OPEN",
		StateClosed:        "CLOSED",
		StateDraft:         "DRAFT",
		NoDescription:      "(no description)",
		LoadingImage:       "Loading inline image preview...",
		ImagePreviewErr:    "(Image preview failed: %v)",
		FileTruncated:      "... (truncated at 256 KiB)",
		BtnImageLink:       "+ Image Link",
		HintImageLink:      "[Ctrl+I] Image",
		NoThemes:           "No themes available.",
		StatusFetching:     "Fetching...",
		StatusPulling:      "Pulling...",
		StatusPushing:      "Pushing...",
		StatusOpening:      "Opening %s...",
		StatusCloning:      "Cloning %s...",
		StatusCopiedSHA:    "Copied SHA %s",
		StatusOpenedURL:    "Opened %s",
		StatusNotGitRepo:   "Not a Git repository",
		StatusDevFolderSet: "Dev folder set: %s",
		ErrCommitEmpty:     "Commit summary cannot be empty",
		ErrPRTitleReq:      "PR title is required",
		ErrIssueTitleReq:   "Issue title is required",
		ErrGHRemoteReq:     "GitHub account and remote required",
	}
}

func koMessages() I18n {
	return I18n{
		Lang: "ko",

		BtnQuick:    "열기",
		BtnFetch:    "페치",
		BtnPull:     "풀",
		BtnPush:     "푸시",
		BtnStash:    "스태시",
		BtnBranch:   "브랜치",
		BtnPRs:      "PR",
		BtnOpenGH:   "GH",
		BtnTheme:    "테마",
		BtnSettings: "설정",
		BtnLogin:    "로그인",
		NoRepo:      "저장소 없음",

		SidebarTabGit:   "Git",
		SidebarTabFiles: "파일",
		LocalChanges:    "로컬 변경사항",
		AllCommits:      "전체 커밋",
		FileExplorer:    "파일 탐색기",
		PullRequests:    "Pull Requests",
		Issues:          "이슈",
		FilterPrompt:    "커밋 검색...",
		SecBranches:     "브랜치",
		SecRemotes:      "원격 저장소",
		SecTags:         "태그",
		SecStashes:      "스태시",
		SecSubmodules:   "서브모듈",
		EmptyBranches:   "브랜치 없음",
		EmptyRemotes:    "원격 없음",
		EmptyTags:       "태그 없음",
		EmptyStashes:    "스태시 없음",
		EmptySubmodule:  "서브모듈 없음",

		ColGraphMsg: "그래프 / 커밋 메시지",
		ColAuthor:   "작성자",
		ColSHA:      "해시",
		ColDate:     "날짜",
		NoCommits:   "커밋이 없습니다.",
		NoMatch:     "%q 와 일치하는 커밋이 없습니다.",

		FilesHeader:   "파일 탐색기",
		FilesHint:     "[Enter] 열기/미리보기  [h/l] 접기/펼치기  [r] 새로고침",
		FilesEmpty:    "저장소에 파일이 없습니다.",
		FileBinaryMsg: "(바이너리 파일 — 미리보기를 지원하지 않습니다)",
		FileDirHint:   "파일을 선택하면 내용이 미리 표시됩니다.",

		ChangesHeader:   "로컬 변경사항 (%d)   [Space] 스테이지  [a] 전체  [u] 해제  [d] 되돌리기  [Ctrl+S] 커밋",
		UnstagedChanges: "스테이지되지 않은 변경 (%d)",
		StagedChanges:   "스테이지된 변경 (%d)",
		SegUnstaged:     "변경됨 (%d)",
		SegStaged:       "스테이지됨 (%d)",
		WorkingClean:    "작업 트리가 깨끗합니다.",
		CommitMsgTitle:  "커밋 메시지",
		SubjectPlaceh:   "커밋 제목을 입력하세요 (필수)...",
		BodyPlaceh:      "상세 설명 (선택 사항)...",
		AmendLabel:      "Amend (Alt+A)",
		CommitBtn:       "✓ 커밋 (Ctrl+S)",
		ChangesTabHint:  "Tab: 파일 / 제목 / 본문 이동",

		TabCommit:           "커밋",
		TabChangedFiles:     "변경된 파일",
		TabChanges:          "변경사항",
		TabFileTree:         "파일 트리",
		SelectCommit:        "커밋을 선택하면 상세 정보가 표시됩니다.",
		DetailWorkingDiff:   "작업 Diff",
		DetailDiffPrefix:    "Diff: ",
		DetailPreviewPrefix: "미리보기: ",
		SelectChangedFile:   "변경된 파일을 선택하면 diff가 표시됩니다.",
		MetaAuthor:          "작성자:",
		MetaDate:            "날짜:",
		MetaCommit:          "커밋:",
		MetaParents:         "부모:",
		MetaChecks:          "CI 체크:",
		ChangedFiles:        "변경된 파일 (%d)  — Enter로 파일 diff 보기",
		ChangedFilesSummary: "%d개 파일 변경",
		NoFiles:             "(변경된 파일 없음)",
		NoDiff:              "(표시할 diff 없음)",
		NoTreeFiles:         "(트리에 파일 없음)",

		PRHeader:    "Pull Requests (%s) %s   [n] 새 PR  [o] 브라우저  [r] 새로고침",
		PRNoRemote:  "이 저장소에 연결된 GitHub 원격이 없습니다.",
		PRNeedLogin: "Pull Request를 보거나 생성하려면 GitHub에 로그인하세요 (L 키).",
		PRNone:      "Pull Request가 없습니다. 'n'으로 새로 만들거나 'r'로 새로고침하세요.",

		IssueHeader:    "이슈 (%s)",
		IssueNoRemote:  "이 저장소에 연결된 GitHub 원격이 없습니다.",
		IssueNeedLogin: "이슈를 보거나 생성하려면 GitHub에 로그인하세요 (L 키).",
		IssueNone:      "이슈가 없습니다. 'n'으로 새로 만들거나 'r'로 새로고침하세요.",
		SelectIssue:    "이슈를 선택하면 상세 내용이 표시됩니다.",
		MetaLabels:     "라벨:",
		MetaComments:   "댓글:",

		WelcomeSubtitle:     "빠른 Git & GitHub 터미널 클라이언트",
		WelcomeQuickActions: "빠른 시작",
		WelcomeOpenLocal:    "저장소 열기 (폴더 탐색기)...",
		WelcomeOpenHint:     "탐색기",
		WelcomeBrowse:       "빠른 열기 / 경로 입력...",
		WelcomeBrowseHint:   "Ctrl+K",
		WelcomeCloneGH:      "GitHub에서 클론...",
		WelcomeCloneHint:    "원격 저장소",
		WelcomeInitHere:     "현재 폴더에 Git 저장소 초기화",
		WelcomeSignIn:       "GitHub OAuth 로그인",
		WelcomeSignInHint:   "Device Flow",
		WelcomeAccount:      "GitHub 계정 (@%s)",
		WelcomeSignedIn:     "로그인됨",
		WelcomeNotSignedIn:  "로그인 안 됨",
		WelcomeTheme:        "테마 변경",
		WelcomeTransparent:  "투명 배경 모드",
		WelcomeDevFolder:    "기본 개발 폴더 설정...",
		WelcomeSetDevFolder: "[s] 개발 폴더로 지정",
		WelcomeWorkspaceHdr: "개발 폴더: %s (%d)",
		WelcomeLanguage:     "언어 설정",
		WelcomeQuit:         "종료",
		WelcomeQuitHint:     "나가기",
		WelcomeRecent:       "최근 저장소",
		WelcomeNoRecent:     "  (최근 열어본 저장소가 없습니다)",
		WelcomeNearby:       "주변 저장소",
		WelcomeNoNearby:     "  (근처에 Git 저장소가 없습니다)",
		WelcomeActiveReturn: "열린 저장소: %s  (Esc / W로 돌아가기)",
		WelcomeBrowserTitle: "폴더 탐색기: ",
		WelcomeBrowserHint:  "[Enter] 열기/이동  [Bksp] 상위폴더  [O] 여기서 열기  [Esc] 뒤로",
		WelcomeNoSubdirs:    "  (하위 폴더가 없습니다)",
		WelcomeFooterHints:  "↑/↓ 이동   Tab 열 전환   Enter 열기   T 테마   G 언어   ? 도움말 ",

		ModalGHTitle:       "GitHub 계정 및 OAuth Device Flow 로그인",
		ModalGHSignedIn:    "● GitHub에 로그인됨",
		ModalGHSignOutHint: "[d] 로그아웃   [Esc] 닫기",
		ModalGHCodePrompt:  "GitHub 인증 페이지에서 아래 1회용 코드를 입력하세요:",
		ModalGHWaiting:     "GitHub 승인을 기다리는 중...",
		ModalGHOpenBrowser: "[o] 브라우저 열기",
		ModalGHNoClientID:  "GitHub OAuth App Client ID가 설정되지 않았습니다.",
		ModalGHClientHint1: "github.com/settings/developers 에서 무료 OAuth App을 생성하고",
		ModalGHClientHint2: "'Enable Device Flow'를 켜거나 SPARKLEGIT_GITHUB_CLIENT_ID를 설정하세요.",
		ModalGHClientLabel: "Client ID:",
		ModalGHClientEnter: "[Enter] 저장 후 로그인 시작   [Esc] 취소",

		ModalQLTitle:       "저장소 열기 / GitHub에서 클론",
		ModalQLTabLocal:    "1. 폴더 탐색기",
		ModalQLTabGitHub:   "2. GitHub에서 클론",
		ModalQLLocalLabel:  "경로 입력 (또는 아래 폴더 탐색):",
		ModalQLPathPlaceh:  "/로컬/저장소/경로 (비워두면 아래 선택 폴더 열기)",
		ModalQLSearchLabel: "GitHub 저장소 검색:",
		ModalQLSearchPlh:   "저장소 이름 또는 설명으로 필터링...",
		ModalQLDestPrefix:  "클론 위치: ",
		ModalQLLoading:     "GitHub 저장소 목록을 불러오는 중...",
		ModalQLNoRepos:     "  (일치하는 저장소가 없습니다)",
		ModalQLNeedLogin:   "GitHub 저장소를 탐색하고 클론하려면 먼저 로그인하세요.",
		ModalQLLocalHints:  "[↑/↓] 이동  [Enter] 열기/진입  [Bksp] 상위폴더  [Ctrl+O] 현재폴더 열기  [Tab] 클론",
		ModalQLGHHints:     "[Enter] 클론 후 열기   [↑/↓] 선택   [Tab] 로컬   [Esc] 닫기",

		ModalBranchTitle: "새 브랜치 만들기",
		ModalBranchLabel: "브랜치 이름:",
		ModalBranchHints: "[Enter] 생성 및 체크아웃   [Esc] 취소",

		ModalPRTitle:      "GitHub Pull Request 생성",
		ModalPRHead:       "Head 브랜치: %s",
		ModalPRTitleLabel: "제목:",
		ModalPRBaseLabel:  "Base 브랜치:",
		ModalPRBodyLabel:  "설명:",
		ModalPRDraft:      "Draft Pull Request로 생성 (Ctrl+D)",
		ModalPRHints:      "[Tab] 다음 필드   [Ctrl+S] PR 생성   [Esc] 취소",

		ModalIssueTitle:      "새 GitHub 이슈 생성",
		ModalIssueTitleLabel: "제목:",
		ModalIssueBodyLabel:  "설명:",
		ModalIssueHints:      "[Tab] 다음 필드   [Ctrl+S] 이슈 생성   [Esc] 취소",

		ModalStashTitle: "작업 내용 스태시 저장",
		ModalStashLabel: "스태시 메시지 (선택):",
		ModalStashHints: "[Enter] 스태시 저장   [Esc] 취소",

		ModalThemeTitle:  "테마 선택 (실시간 미리보기)",
		ModalThemeCustom: "사용자 JSON 테마 경로: ",
		ModalThemeHints:  "[↑/↓] 미리보기   [B] 투명배경   [Enter] 적용   [Esc] 되돌리기",

		ModalLangTitle: "언어 선택 (Language)",
		ModalLangHints: "[↑/↓] 선택   [Enter] 적용 및 저장   [Esc] 취소",

		ModalHelpTitle: "SparkleGit — 키보드 및 마우스 단축키",
		ModalHelpClose: "[Esc] 또는 [?] 키로 닫기",

		BtnClose:   "닫기",
		BtnCreate:  "생성",
		BtnSave:    "저장",
		BtnApply:   "적용",
		BtnSignOut: "로그아웃",
		BtnClone:   "클론",

		ConfirmCancelBtn:            "취소",
		ConfirmConfirmBtn:           "확인",
		ConfirmHints:                "[←/→/Tab] 선택   [y/Enter] 확인   [n/Esc] 취소",
		ConfirmDiscardTitle:         "로컬 변경사항 버리기",
		ConfirmDiscardMsg:           "다음 파일의 커밋되지 않은 변경사항을 영구적으로 버리시겠습니까?\n%s\n\n이 작업은 되돌릴 수 없습니다.",
		ConfirmDeleteBranchTitle:    "브랜치 삭제",
		ConfirmDeleteBranchMsg:      "로컬 브랜치 '%s'을(를) 삭제하시겠습니까?\n\n저장소에서 해당 브랜치가 제거됩니다.",
		ConfirmForceDeleteBranchMsg: "로컬 브랜치 '%s'을(를) 강제 삭제(-D)하시겠습니까?\n\n병합되지 않은 커밋에 접근할 수 없게 될 수 있습니다.",
		ErrDeleteCurrentBranch:      "현재 체크아웃된 브랜치는 삭제할 수 없습니다.",
		ConfirmStashDropTitle:       "스태시 삭제",
		ConfirmStashDropMsg:         "%s (%s) 항목을 영구 삭제하시겠습니까?\n\n삭제된 스태시는 복구할 수 없습니다.",
		ConfirmCheckoutTitle:        "브랜치/레퍼런스 체크아웃",
		ConfirmCheckoutMsg:          "'%s'(으)로 체크아웃하시겠습니까?",
		ConfirmDirtyWarning:         "주의: 커밋되지 않은 로컬 변경사항 %d개가 있어 충돌하거나 새 브랜치로 이동될 수 있습니다.",
		ConfirmStashPopTitle:        "스태시 적용 후 삭제 (Pop)",
		ConfirmStashPopMsg:          "%s (%s) 변경사항을 작업 트리에 적용하고 목록에서 제거하시겠습니까?\n\n작업 중인 파일과 겹치면 충돌이 발생할 수 있습니다.",
		ConfirmPullTitle:            "원격 변경사항 Pull",
		ConfirmPullMsg:              "원격 저장소의 최신 변경사항을 '%s' 브랜치로 Pull하시겠습니까?",
		ConfirmPushTitle:            "원격 저장소로 Push",
		ConfirmPushMsg:              "'%s' 브랜치의 로컬 커밋을 원격 저장소로 Push하시겠습니까?",
		ConfirmAmendTitle:           "직전 커밋 수정 (Amend)",
		ConfirmAmendMsg:             "스테이지된 변경사항과 메시지로 직전 커밋의 이력을 덮어쓰시겠습니까?\n\n이미 공유 원격에 Push한 커밋은 Amend하지 않는 것이 좋습니다.",
		ConfirmInitTitle:            "Git 저장소 초기화",
		ConfirmInitMsg:              "다음 경로에 새 Git 저장소를 초기화하시겠습니까?\n%s",
		ConfirmSignOutTitle:         "GitHub 로그아웃",
		ConfirmSignOutMsg:           "@%s 계정에서 로그아웃하고 저장된 GitHub OAuth 토큰을 삭제하시겠습니까?",
		ConfirmQuitTitle:            "SparkleGit 종료",
		ConfirmQuitMsg:              "SparkleGit을 종료할까요?",
		StatusSignedOut:             "GitHub에서 로그아웃되었습니다",

		PushModalTitle:   "푸시",
		PushTargetLabel:  "대상:",
		PushModeNormal:   "일반 푸시",
		PushModeTagsOnly: "태그만 푸시 (--tags)",
		PushOptForce:     "포스 푸시 (--force-with-lease)",
		PushOptTags:      "태그 함께 푸시 (--tags)",
		PushForceWarn:    "포스 푸시는 이 브랜치의 원격 커밋 이력을 덮어씁니다.",

		CtxCloseTab:       "탭 닫기",
		CtxOpenRepoGH:     "GitHub에서 저장소 열기",
		CtxCheckoutBranch: "%s 체크아웃",
		CtxCreateBranch:   "새 브랜치 만들기...",
		CtxDeleteBranch:   "브랜치 삭제",
		CtxOpenGH:         "GitHub에서 열기",
		CtxJumpToCommit:   "커밋으로 이동",
		CtxCheckoutTag:    "태그 %s 체크아웃",
		CtxPopStash:       "스태시 꺼내기 (Pop)",
		CtxDropStash:      "스태시 삭제 (Drop)",
		CtxCopySHA:        "커밋 SHA 복사",
		CtxCreateBranchAt: "여기에 브랜치 만들기...",
		CtxCheckoutCommit: "커밋 체크아웃",
		CtxOpenCommitGH:   "GitHub에서 커밋 열기",
		CtxStageFile:      "파일 스테이지",
		CtxUnstageFile:    "스테이지 해제",
		CtxDiscardChanges: "변경사항 되돌리기",

		ModalGHOpenSetup:  "↗ GitHub OAuth App 생성 페이지 열기",
		ModalGHStartLogin: "로그인 시작",
		ModalGHCopyCode:   "❐ 코드 복사",
		ModalGHOpenDevice: "↗ 브라우저에서 열기",
		StatusCopiedCode:  "코드 복사됨: %s",

		ModalSettingsTitle:        "설정",
		SettingLayout:             "레이아웃",
		SettingRandomTheme:        "시작 시 랜덤 테마 (낮/밤)",
		SettingShowWelcome:        "시작 시 웰컴 보기",
		SettingAutoUpdate:         "자동 업데이트 확인",
		SettingCheckNow:           "지금 확인",
		SettingChecking:           "확인 중…",
		SettingUpdateAction:       "업데이트",
		SettingUpdating:           "업데이트 중…",
		SettingAutoFetch:          "자동 Fetch",
		SettingAutoFetchOff:       "꺼짐",
		SettingAutoFetchEvery:     "%d분마다",
		SettingUpdateAvail:        "새 버전 %s 사용 가능",
		SettingUpdateOpen:         "열기 ↗",
		SettingUpdateBrew:         "새 버전 %s 업데이트 (Homebrew)",
		SettingUpdateBrewRunning:  "Homebrew 업데이트 중...",
		SettingUpdateDone:         "%s 업데이트 완료 · 다시 시작",
		SettingUpdateDoneNoVer:    "업데이트 완료 · 다시 시작",
		StatusUpdatingBrew:        "Homebrew로 업데이트 중...",
		StatusUpdateComplete:      "✓ %s 업데이트 완료 — 우하단 다시 시작을 누르세요",
		StatusUpdateCompleteNoVer: "✓ 업데이트 완료 — 우하단 다시 시작을 누르세요",
		StatusUpToDate:            "✓ 최신 버전입니다 (%s)",
		StatusUpdateCheckFailed:   "업데이트 확인 실패",
		BtnRestart:                "다시 시작",
		TooltipRestart:            "새 버전 적용을 위해 SparkleGit 다시 시작",
		LayoutVertical:            "세로 분할",
		LayoutHorizontal:          "가로 분할",
		SettingGitHub:             "GitHub 계정",
		SettingAIAgent:            "AI 에이전트",
		ModalAgentTitle:           "AI 에이전트",
		SettingAIModel:            "AI 모델",
		ModalModelTitle:           "AI 모델",
		ModelDefault:              "기본값",
		ModelsLoading:             "모델 목록 불러오는 중...",
		BtnAIGenerate:             "✦ 자동작성",
		AgentAuto:                 "자동 (설치된 CLI 우선)",
		AgentOff:                  "사용 안 함",
		AgentInstalled:            "설치됨",
		AgentNotFound:             "미설치",
		StatusAIGenerating:        "커밋 메시지 생성 중...",
		StatusAIGenerated:         "커밋 메시지 생성 완료 (%s)",

		StatusReady:        "준비됨",
		StatusHints:        "Ctrl+K 열기   W 홈   T 테마   G 언어   ? 도움말   q 종료 ",
		StatusLoaded:       "%s 불러옴 (커밋 %d개, 변경 %d개)",
		FooterCommits:      "커밋 %d개",
		ListActionsHint:    "[n] 새로 만들기  [o] 열기  [r] 새로고침",
		OpenHint:           "[o] 열기",
		ComposerHint:       "[Ctrl+S] 커밋  [Alt+A] Amend  [S] 스태시",
		WelcomeBrowseHintR: "[s] 개발폴더 · [Bksp] 상위",
		MetaState:          "상태:",
		MetaBranches:       "브랜치:",
		StateOpen:          "열림",
		StateClosed:        "닫힘",
		StateDraft:         "초안",
		NoDescription:      "(설명 없음)",
		LoadingImage:       "이미지 미리보기 불러오는 중...",
		ImagePreviewErr:    "(이미지 미리보기 실패: %v)",
		FileTruncated:      "... (256 KiB에서 잘림)",
		BtnImageLink:       "+ 이미지 링크",
		HintImageLink:      "[Ctrl+I] 이미지",
		NoThemes:           "사용 가능한 테마가 없습니다.",
		StatusFetching:     "가져오는 중...",
		StatusPulling:      "Pull 중...",
		StatusPushing:      "Push 중...",
		StatusOpening:      "%s 여는 중...",
		StatusCloning:      "%s 클론 중...",
		StatusCopiedSHA:    "SHA 복사됨: %s",
		StatusOpenedURL:    "열림: %s",
		StatusNotGitRepo:   "Git 저장소가 아닙니다",
		StatusDevFolderSet: "개발 폴더 설정됨: %s",
		ErrCommitEmpty:     "커밋 요약을 입력하세요",
		ErrPRTitleReq:      "PR 제목을 입력하세요",
		ErrIssueTitleReq:   "이슈 제목을 입력하세요",
		ErrGHRemoteReq:     "GitHub 계정과 원격 저장소가 필요합니다",
	}
}

func jaMessages() I18n {
	m := enMessages()
	m.Lang = "ja"
	m.ModalGHTitle = "GitHub アカウントとデバイス認証"
	m.ModalGHSignedIn = "● GitHub にログイン済み"
	m.ModalGHCodePrompt = "GitHub でこのワンタイムコードを入力して SparkleGit を認証してください。"
	m.ModalGHWaiting = "GitHub の認証を待っています…"
	m.ModalGHNoClientID = "GitHub OAuth App のクライアント ID が未設定です。"
	m.ModalGHClientHint1 = "github.com/settings/developers で無料の OAuth App を作成し、"
	m.ModalGHClientHint2 = "「Enable Device Flow」を有効にするか、SPARKLEGIT_GITHUB_CLIENT_ID を設定してください。"
	m.ModalGHClientLabel = "クライアント ID："
	m.ModalQLTabLocal = "1. フォルダエクスプローラー"
	m.ModalQLTabGitHub = "2. GitHub からクローン"
	m.ModalBranchTitle = "ブランチを作成"
	m.ModalStashTitle = "変更をスタッシュ"
	m.ModalPRTitle = "プルリクエストを作成"
	m.BtnQuick = "開く"
	m.BtnStash = "スタッシュ"
	m.BtnBranch = "ブランチ"
	m.BtnTheme = "テーマ"
	m.BtnSettings = "設定"
	m.BtnLogin = "ログイン"
	m.NoRepo = "リポジトリなし"
	m.SidebarTabGit = "Git"
	m.SidebarTabFiles = "ファイル"
	m.LocalChanges = "ローカル変更"
	m.AllCommits = "すべてのコミット"
	m.FileExplorer = "ファイル探索"
	m.FilterPrompt = "コミット検索..."
	m.SecBranches = "ブランチ"
	m.SecRemotes = "リモート"
	m.SecTags = "タグ"
	m.SecStashes = "スタッシュ"
	m.SecSubmodules = "サブモジュール"
	m.ColGraphMsg = "グラフ / コミットメッセージ"
	m.ColAuthor = "作成者"
	m.ColDate = "日時"
	m.FilesHeader = "ファイルエクスプローラー"
	m.FilesEmpty = "ファイルがありません。"
	m.FileBinaryMsg = "(バイナリファイル — プレビュー不可)"
	m.TabCommit = "コミット"
	m.SegUnstaged = "未ステージ (%d)"
	m.SegStaged = "ステージ済 (%d)"
	m.TabChangedFiles = "変更ファイル"
	m.TabChanges = "変更点"
	m.TabFileTree = "ファイルツリー"
	m.ChangedFilesSummary = "%d件のファイル変更"
	m.WelcomeSubtitle = "高速なGit & GitHubターミナルクライアント"
	m.WelcomeQuickActions = "クイックアクション"
	m.WelcomeOpenLocal = "リポジトリを開く (フォルダ探索)..."
	m.WelcomeBrowse = "クイック起動 / パス入力..."
	m.WelcomeCloneGH = "GitHubからクローン..."
	m.WelcomeInitHere = "現在のフォルダでGit初期化"
	m.WelcomeSignIn = "GitHub OAuth ログイン"
	m.WelcomeTheme = "テーマ変更"
	m.WelcomeTransparent = "透過背景モード"
	m.WelcomeDevFolder = "開発フォルダ設定..."
	m.WelcomeSetDevFolder = "[s] 開発フォルダに設定"
	m.WelcomeWorkspaceHdr = "開発フォルダ: %s (%d)"
	m.WelcomeLanguage = "言語設定"
	m.WelcomeQuit = "終了"
	m.WelcomeRecent = "最近のリポジトリ"
	m.WelcomeNearby = "近くのリポジトリ"
	m.ModalThemeTitle = "テーマ選択 (ライブプレビュー)"
	m.ModalLangTitle = "言語選択 (Language)"
	m.ModalHelpTitle = "SparkleGit — ショートカット一覧"
	m.StatusReady = "準備完了"
	m.StatusHints = "Ctrl+K 開く   W ホーム   T テーマ   G 言語   ? ヘルプ   q 終了 "
	m.DetailWorkingDiff = "作業差分"
	m.DetailDiffPrefix = "差分: "
	m.DetailPreviewPrefix = "プレビュー: "
	m.SelectChangedFile = "変更ファイルを選択すると差分が表示されます。"
	m.ConfirmCancelBtn = "キャンセル"
	m.ConfirmConfirmBtn = "確認"
	m.ConfirmHints = "[←/→/Tab] 選択   [y/Enter] 確認   [n/Esc] キャンセル"
	m.ConfirmDiscardTitle = "ローカル変更を破棄"
	m.ConfirmDiscardMsg = "次のファイルの未コミット変更を完全に破棄しますか？\n%s\n\nこの操作は元に戻せません。"
	m.ConfirmDeleteBranchTitle = "ブランチを削除"
	m.ConfirmDeleteBranchMsg = "ローカルブランチ '%s' を削除しますか？\n\nリポジトリからこのブランチ参照が削除されます。"
	m.ConfirmForceDeleteBranchMsg = "ローカルブランチ '%s' を強制削除 (-D) しますか？\n\n未マージのコミットにアクセスできなくなる可能性があります。"
	m.ErrDeleteCurrentBranch = "現在チェックアウト中のブランチは削除できません。"
	m.ConfirmStashDropTitle = "スタッシュを削除"
	m.ConfirmStashDropMsg = "%s (%s) を完全に削除しますか？\n\nこのスタッシュは復元できません。"
	m.ConfirmCheckoutTitle = "チェックアウトの確認"
	m.ConfirmCheckoutMsg = "'%s' に切り替えますか？"
	m.ConfirmDirtyWarning = "注意: 未コミットの変更が %d 件あり、競合または引き継がれる可能性があります。"
	m.ConfirmStashPopTitle = "スタッシュを適用して削除 (Pop)"
	m.ConfirmStashPopMsg = "%s (%s) を適用して削除しますか？\n\n作業ツリーと重複する場合は競合が発生することがあります。"
	m.ConfirmPullTitle = "リモートから Pull"
	m.ConfirmPullMsg = "リモートの最新変更を '%s' に Pull しますか？"
	m.ConfirmPushTitle = "リモートへ Push"
	m.ConfirmPushMsg = "'%s' のローカルコミットをリモートへ Push しますか？"
	m.ConfirmAmendTitle = "直前のコミットを修正 (Amend)"
	m.ConfirmAmendMsg = "ステージ済みの変更とメッセージで直前のコミット履歴を上書きしますか？\n\n共有リモートに Push 済みのコミットは Amend しないでください。"
	m.ConfirmInitTitle = "Git リポジトリを初期化"
	m.ConfirmInitMsg = "次のフォルダに新しい Git リポジトリを初期化しますか？\n%s"
	m.ConfirmSignOutTitle = "GitHub からログアウト"
	m.ConfirmSignOutMsg = "@%s からログアウトし、保存された GitHub OAuth トークンを削除しますか？"
	m.ConfirmQuitTitle = "SparkleGit を終了"
	m.ConfirmQuitMsg = "SparkleGit を終了しますか？"
	m.StatusSignedOut = "GitHub からログアウトしました"
	m.BtnClose = "閉じる"
	m.BtnCreate = "作成"
	m.BtnSave = "保存"
	m.BtnApply = "適用"
	m.BtnSignOut = "ログアウト"
	m.BtnClone = "クローン"
	m.Issues = "イシュー"
	m.IssueHeader = "イシュー (%s)"
	m.IssueNoRemote = "このリポジトリに GitHub リモートが設定されていません。"
	m.IssueNeedLogin = "イシューを表示・作成するには GitHub にログインしてください (L)。"
	m.IssueNone = "イシューが見つかりません。'n' で新規作成、'r' で更新。"
	m.SelectIssue = "イシューを選択すると詳細が表示されます。"
	m.MetaLabels = "ラベル:"
	m.MetaComments = "コメント:"
	m.ModalIssueTitle = "新しい GitHub イシューを作成"
	m.ModalIssueTitleLabel = "タイトル:"
	m.ModalIssueBodyLabel = "説明:"
	m.ModalIssueHints = "[Tab] 次の項目   [Ctrl+S] 作成   [Esc] キャンセル"
	m.CtxCloseTab = "タブを閉じる"
	m.CtxOpenRepoGH = "GitHub でリポジトリを開く"
	m.CtxCheckoutBranch = "%s をチェックアウト"
	m.CtxCreateBranch = "新しいブランチを作成..."
	m.CtxDeleteBranch = "ブランチを削除"
	m.CtxOpenGH = "GitHub で開く"
	m.CtxJumpToCommit = "コミットへ移動"
	m.CtxCheckoutTag = "タグ %s をチェックアウト"
	m.CtxPopStash = "スタッシュを適用 (Pop)"
	m.CtxDropStash = "スタッシュを削除 (Drop)"
	m.CtxCopySHA = "コミット SHA をコピー"
	m.CtxCreateBranchAt = "ここにブランチを作成..."
	m.CtxCheckoutCommit = "コミットをチェックアウト"
	m.CtxOpenCommitGH = "GitHub でコミットを開く"
	m.CtxStageFile = "ファイルをステージ"
	m.CtxUnstageFile = "ステージ解除"
	m.CtxDiscardChanges = "変更を破棄"
	m.PushModalTitle = "Push"
	m.PushTargetLabel = "対象:"
	m.PushModeNormal = "通常 Push"
	m.PushModeTagsOnly = "タグのみ Push (--tags)"
	m.PushOptForce = "強制 Push (--force-with-lease)"
	m.PushOptTags = "タグも含めて Push (--tags)"
	m.PushForceWarn = "強制 Push はこのブランチのリモート履歴を上書きします。"
	m.FooterCommits = "%d 件のコミット"
	m.ListActionsHint = "[n] 新規  [o] 開く  [r] 更新"
	m.OpenHint = "[o] 開く"
	m.ComposerHint = "[Ctrl+S] コミット  [Alt+A] Amend  [S] スタッシュ"
	m.WelcomeBrowseHintR = "[s] 開発フォルダ · [Bksp] 上へ"
	m.MetaState = "状態:"
	m.MetaBranches = "ブランチ:"
	m.StateOpen = "オープン"
	m.StateClosed = "クローズ"
	m.StateDraft = "下書き"
	m.NoDescription = "(説明なし)"
	m.LoadingImage = "画像プレビューを読み込み中..."
	m.ImagePreviewErr = "(画像プレビュー失敗: %v)"
	m.FileTruncated = "... (256 KiB で切り詰め)"
	m.BtnImageLink = "+ 画像リンク"
	m.HintImageLink = "[Ctrl+I] 画像"
	m.NoThemes = "利用可能なテーマがありません。"
	m.StatusFetching = "Fetch 中..."
	m.StatusPulling = "Pull 中..."
	m.StatusPushing = "Push 中..."
	m.StatusOpening = "%s を開いています..."
	m.StatusCloning = "%s をクローン中..."
	m.StatusCopiedSHA = "SHA をコピー: %s"
	m.StatusOpenedURL = "開きました: %s"
	m.StatusNotGitRepo = "Git リポジトリではありません"
	m.StatusDevFolderSet = "開発フォルダ設定: %s"
	m.ErrCommitEmpty = "コミット要約を入力してください"
	m.ErrPRTitleReq = "PR タイトルを入力してください"
	m.ErrIssueTitleReq = "イシュータイトルを入力してください"
	m.ModalGHOpenSetup = "↗ GitHub OAuth App 作成ページを開く"
	m.ModalGHStartLogin = "ログイン開始"
	m.ModalGHCopyCode = "❐ コードをコピー"
	m.ModalGHOpenDevice = "↗ ブラウザで開く"
	m.StatusCopiedCode = "コードをコピーしました: %s"
	m.ModalSettingsTitle = "設定"
	m.SettingLayout = "レイアウト"
	m.SettingRandomTheme = "起動時ランダムテーマ (昼/夜)"
	m.SettingShowWelcome = "起動時にウェルカム画面を表示"
	m.SettingAutoUpdate = "自動アップデート確認"
	m.SettingCheckNow = "今すぐ確認"
	m.SettingChecking = "確認中…"
	m.SettingUpdateAction = "アップデート"
	m.SettingUpdating = "アップデート中…"
	m.SettingAutoFetch = "自動 Fetch"
	m.SettingAutoFetchOff = "オフ"
	m.SettingAutoFetchEvery = "%d分ごと"
	m.SettingUpdateAvail = "新バージョン %s"
	m.SettingUpdateOpen = "開く ↗"
	m.SettingUpdateBrew = "%s へアップデート (Homebrew)"
	m.SettingUpdateBrewRunning = "Homebrew でアップデート中..."
	m.SettingUpdateDone = "%s へアップデート完了 · 再起動"
	m.SettingUpdateDoneNoVer = "アップデート完了 · 再起動"
	m.StatusUpdatingBrew = "Homebrew でアップデート中..."
	m.StatusUpdateComplete = "✓ %s へアップデート完了 — 右下の再起動をクリック"
	m.StatusUpdateCompleteNoVer = "✓ アップデート完了 — 右下の再起動をクリック"
	m.StatusUpToDate = "✓ 最新バージョンです (%s)"
	m.StatusUpdateCheckFailed = "アップデート確認に失敗しました"
	m.BtnRestart = "再起動"
	m.TooltipRestart = "SparkleGit を再起動して更新を適用"
	m.LayoutVertical = "縦分割"
	m.LayoutHorizontal = "横分割"
	m.SettingGitHub = "GitHub アカウント"
	m.SettingAIAgent = "AI エージェント"
	m.ModalAgentTitle = "AI エージェント"
	m.SettingAIModel = "AI モデル"
	m.ModalModelTitle = "AI モデル"
	m.ModelDefault = "デフォルト"
	m.ModelsLoading = "モデル一覧を読み込み中..."
	m.BtnAIGenerate = "✦ 自動作成"
	m.AgentAuto = "自動 (検出されたCLI)"
	m.AgentOff = "オフ"
	m.AgentInstalled = "導入済み"
	m.AgentNotFound = "未導入"
	m.StatusAIGenerating = "コミットメッセージ生成中..."
	m.StatusAIGenerated = "コミットメッセージを生成しました (%s)"
	m.ErrGHRemoteReq = "GitHub アカウントとリモートが必要です"
	return m
}

func zhCNMessages() I18n {
	m := enMessages()
	m.Lang = "zh-CN"
	m.ModalGHTitle = "GitHub 账户与设备授权"
	m.ModalGHSignedIn = "● 已登录 GitHub"
	m.ModalGHCodePrompt = "在 GitHub 输入此一次性代码以授权 SparkleGit："
	m.ModalGHWaiting = "正在等待 GitHub 授权…"
	m.ModalGHNoClientID = "尚未配置 GitHub OAuth 应用的客户端 ID。"
	m.ModalGHClientHint1 = "请在 github.com/settings/developers 创建免费的 OAuth 应用，"
	m.ModalGHClientHint2 = "勾选「Enable Device Flow」，或设置 SPARKLEGIT_GITHUB_CLIENT_ID。"
	m.ModalGHClientLabel = "客户端 ID："
	m.ModalQLTabLocal = "1. 文件夹浏览器"
	m.ModalQLTabGitHub = "2. 从 GitHub 克隆"
	m.ModalBranchTitle = "创建分支"
	m.ModalStashTitle = "储藏更改"
	m.ModalPRTitle = "创建拉取请求"
	m.BtnQuick = "打开"
	m.BtnStash = "贮藏"
	m.BtnBranch = "分支"
	m.BtnTheme = "主题"
	m.BtnSettings = "设置"
	m.BtnLogin = "登录"
	m.NoRepo = "无仓库"
	m.SidebarTabGit = "Git"
	m.SidebarTabFiles = "文件"
	m.LocalChanges = "本地更改"
	m.AllCommits = "所有提交"
	m.FileExplorer = "文件浏览器"
	m.FilterPrompt = "搜索提交..."
	m.SecBranches = "分支"
	m.SecRemotes = "远程仓库"
	m.SecTags = "标签"
	m.SecStashes = "贮藏"
	m.SecSubmodules = "子模块"
	m.ColGraphMsg = "提交图 / 提交信息"
	m.ColAuthor = "作者"
	m.ColDate = "日期"
	m.FilesHeader = "文件浏览器"
	m.FilesEmpty = "仓库中没有文件。"
	m.FileBinaryMsg = "(二进制文件 — 无法预览)"
	m.TabCommit = "提交"
	m.SegUnstaged = "未暂存 (%d)"
	m.SegStaged = "已暂存 (%d)"
	m.ChangedFilesSummary = "%d 个文件已更改"
	m.TabChangedFiles = "更改的文件"
	m.TabChanges = "更改"
	m.TabFileTree = "文件树"
	m.WelcomeSubtitle = "快速的 Git & GitHub 终端客户端"
	m.WelcomeQuickActions = "快速操作"
	m.WelcomeOpenLocal = "打开仓库 (文件夹浏览)..."
	m.WelcomeBrowse = "快速打开 / 输入路径..."
	m.WelcomeCloneGH = "从 GitHub 克隆..."
	m.WelcomeInitHere = "在此目录初始化 Git 仓库"
	m.WelcomeSignIn = "GitHub OAuth 登录"
	m.WelcomeTheme = "切换主题"
	m.WelcomeTransparent = "透明背景模式"
	m.WelcomeDevFolder = "设置开发目录..."
	m.WelcomeSetDevFolder = "[s] 设为开发目录"
	m.WelcomeWorkspaceHdr = "开发目录: %s (%d)"
	m.WelcomeLanguage = "语言设置"
	m.WelcomeQuit = "退出"
	m.WelcomeRecent = "最近打开的仓库"
	m.WelcomeNearby = "附近的仓库"
	m.ModalThemeTitle = "选择主题 (实时预览)"
	m.ModalLangTitle = "选择语言 (Language)"
	m.ModalHelpTitle = "SparkleGit — 快捷键列表"
	m.StatusReady = "就绪"
	m.StatusHints = "Ctrl+K 打开   W 主页   T 主题   G 语言   ? 帮助   q 退出 "
	m.DetailWorkingDiff = "工作区差异"
	m.DetailDiffPrefix = "差异: "
	m.DetailPreviewPrefix = "预览: "
	m.SelectChangedFile = "选择已更改的文件以查看差异。"
	m.ConfirmCancelBtn = "取消"
	m.ConfirmConfirmBtn = "确认"
	m.ConfirmHints = "[←/→/Tab] 选择   [y/Enter] 确认   [n/Esc] 取消"
	m.ConfirmDiscardTitle = "放弃本地更改"
	m.ConfirmDiscardMsg = "确定永久放弃以下文件的未提交更改？\n%s\n\n此操作不可撤销。"
	m.ConfirmDeleteBranchTitle = "删除分支"
	m.ConfirmDeleteBranchMsg = "确定删除本地分支 '%s'？\n\n该分支引用将从仓库中移除。"
	m.ConfirmForceDeleteBranchMsg = "确定强制删除本地分支 '%s' (-D)？\n\n该分支上未合并的提交可能会无法访问。"
	m.ErrDeleteCurrentBranch = "无法删除当前检出的分支。"
	m.ConfirmStashDropTitle = "删除贮藏"
	m.ConfirmStashDropMsg = "确定永久删除 %s (%s)？\n\n删除后将无法恢复。"
	m.ConfirmCheckoutTitle = "检出分支/引用"
	m.ConfirmCheckoutMsg = "确定切换到 '%s'？"
	m.ConfirmDirtyWarning = "注意：当前有 %d 个未提交的本地更改，可能会发生冲突或被带入目标分支。"
	m.ConfirmStashPopTitle = "应用并删除贮藏 (Pop)"
	m.ConfirmStashPopMsg = "确定应用并移除 %s (%s)？\n\n若与当前工作区修改重叠，可能会产生合并冲突。"
	m.ConfirmPullTitle = "从远程拉取 (Pull)"
	m.ConfirmPullMsg = "确定将远程最新更改拉取到 '%s'？"
	m.ConfirmPushTitle = "推送到远程 (Push)"
	m.ConfirmPushMsg = "确定将 '%s' 的本地提交推送到远程仓库？"
	m.ConfirmAmendTitle = "修补上次提交 (Amend)"
	m.ConfirmAmendMsg = "确定用当前暂存的更改和信息改写最近一次提交？\n\n请避免修补已推送到共享远程的提交。"
	m.ConfirmInitTitle = "初始化 Git 仓库"
	m.ConfirmInitMsg = "确定在以下目录初始化新的 Git 仓库？\n%s"
	m.ConfirmSignOutTitle = "退出 GitHub 登录"
	m.ConfirmSignOutMsg = "确定退出 @%s 并清除已保存的 GitHub OAuth 令牌？"
	m.ConfirmQuitTitle = "退出 SparkleGit"
	m.ConfirmQuitMsg = "确定要退出 SparkleGit 吗？"
	m.StatusSignedOut = "已退出 GitHub 登录"
	m.BtnClose = "关闭"
	m.BtnCreate = "创建"
	m.BtnSave = "保存"
	m.BtnApply = "应用"
	m.BtnSignOut = "退出登录"
	m.BtnClone = "克隆"
	m.Issues = "议题 (Issues)"
	m.IssueHeader = "议题 (%s)"
	m.IssueNoRemote = "未检测到此仓库的 GitHub 远程仓库。"
	m.IssueNeedLogin = "请先登录 GitHub (按 L) 以查看和创建议题。"
	m.IssueNone = "暂无议题。按 'n' 新建或 'r' 刷新。"
	m.SelectIssue = "选择一个议题以查看详情。"
	m.MetaLabels = "标签:"
	m.MetaComments = "评论:"
	m.ModalIssueTitle = "创建 GitHub 议题"
	m.ModalIssueTitleLabel = "标题:"
	m.ModalIssueBodyLabel = "描述:"
	m.ModalIssueHints = "[Tab] 下一项   [Ctrl+S] 创建议题   [Esc] 取消"
	m.CtxCloseTab = "关闭标签页"
	m.CtxOpenRepoGH = "在 GitHub 中打开仓库"
	m.CtxCheckoutBranch = "检出 %s"
	m.CtxCreateBranch = "新建分支..."
	m.CtxDeleteBranch = "删除分支"
	m.CtxOpenGH = "在 GitHub 中打开"
	m.CtxJumpToCommit = "跳转到提交"
	m.CtxCheckoutTag = "检出标签 %s"
	m.CtxPopStash = "应用并删除贮藏 (Pop)"
	m.CtxDropStash = "删除贮藏 (Drop)"
	m.CtxCopySHA = "复制提交 SHA"
	m.CtxCreateBranchAt = "在此处创建分支..."
	m.CtxCheckoutCommit = "检出提交"
	m.CtxOpenCommitGH = "在 GitHub 中打开提交"
	m.CtxStageFile = "暂存文件"
	m.CtxUnstageFile = "取消暂存"
	m.CtxDiscardChanges = "放弃更改"
	m.PushModalTitle = "推送 (Push)"
	m.PushTargetLabel = "目标:"
	m.PushModeNormal = "普通推送"
	m.PushModeTagsOnly = "仅推送标签 (--tags)"
	m.PushOptForce = "强制推送 (--force-with-lease)"
	m.PushOptTags = "同时推送标签 (--tags)"
	m.PushForceWarn = "强制推送会重写此分支的远程历史记录。"
	m.FooterCommits = "%d 次提交"
	m.ListActionsHint = "[n] 新建  [o] 打开  [r] 刷新"
	m.OpenHint = "[o] 打开"
	m.ComposerHint = "[Ctrl+S] 提交  [Alt+A] Amend  [S] 贮藏"
	m.WelcomeBrowseHintR = "[s] 开发目录 · [Bksp] 上级"
	m.MetaState = "状态:"
	m.MetaBranches = "分支:"
	m.StateOpen = "开启"
	m.StateClosed = "已关闭"
	m.StateDraft = "草稿"
	m.NoDescription = "(无描述)"
	m.LoadingImage = "正在加载图片预览..."
	m.ImagePreviewErr = "(图片预览失败: %v)"
	m.FileTruncated = "... (已在 256 KiB 处截断)"
	m.BtnImageLink = "+ 图片链接"
	m.HintImageLink = "[Ctrl+I] 图片"
	m.NoThemes = "没有可用主题。"
	m.StatusFetching = "正在拉取远程信息..."
	m.StatusPulling = "正在 Pull..."
	m.StatusPushing = "正在 Push..."
	m.StatusOpening = "正在打开 %s..."
	m.StatusCloning = "正在克隆 %s..."
	m.StatusCopiedSHA = "已复制 SHA: %s"
	m.StatusOpenedURL = "已打开 %s"
	m.StatusNotGitRepo = "不是 Git 仓库"
	m.StatusDevFolderSet = "已设置开发目录: %s"
	m.ErrCommitEmpty = "提交摘要不能为空"
	m.ErrPRTitleReq = "请输入 PR 标题"
	m.ErrIssueTitleReq = "请输入议题标题"
	m.ModalGHOpenSetup = "↗ 打开 GitHub OAuth App 创建页面"
	m.ModalGHStartLogin = "开始登录"
	m.ModalGHCopyCode = "❐ 复制验证码"
	m.ModalGHOpenDevice = "↗ 在浏览器中打开"
	m.StatusCopiedCode = "已复制验证码: %s"
	m.ModalSettingsTitle = "设置"
	m.SettingLayout = "布局"
	m.SettingRandomTheme = "启动时随机主题 (昼/夜)"
	m.SettingShowWelcome = "启动时显示欢迎页"
	m.SettingAutoUpdate = "自动检查更新"
	m.SettingCheckNow = "立即检查"
	m.SettingChecking = "检查中…"
	m.SettingUpdateAction = "更新"
	m.SettingUpdating = "更新中…"
	m.SettingAutoFetch = "自动 Fetch"
	m.SettingAutoFetchOff = "关闭"
	m.SettingAutoFetchEvery = "每 %d 分钟"
	m.SettingUpdateAvail = "新版本 %s 可用"
	m.SettingUpdateOpen = "打开 ↗"
	m.SettingUpdateBrew = "更新到 %s (Homebrew)"
	m.SettingUpdateBrewRunning = "正在通过 Homebrew 更新..."
	m.SettingUpdateDone = "已更新到 %s · 重启"
	m.SettingUpdateDoneNoVer = "更新完成 · 重启"
	m.StatusUpdatingBrew = "正在通过 Homebrew 更新..."
	m.StatusUpdateComplete = "✓ 已更新到 %s — 点击右下角重启"
	m.StatusUpdateCompleteNoVer = "✓ 更新完成 — 点击右下角重启"
	m.StatusUpToDate = "✓ 已是最新版本 (%s)"
	m.StatusUpdateCheckFailed = "检查更新失败"
	m.BtnRestart = "重启"
	m.TooltipRestart = "重启 SparkleGit 以应用更新"
	m.LayoutVertical = "左右分栏"
	m.LayoutHorizontal = "上下分栏"
	m.SettingGitHub = "GitHub 账号"
	m.SettingAIAgent = "AI 代理"
	m.ModalAgentTitle = "AI 代理"
	m.SettingAIModel = "AI 模型"
	m.ModalModelTitle = "AI 模型"
	m.ModelDefault = "默认"
	m.ModelsLoading = "正在加载模型..."
	m.BtnAIGenerate = "✦ 自动编写"
	m.AgentAuto = "自动 (优先已安装)"
	m.AgentOff = "关闭"
	m.AgentInstalled = "已安装"
	m.AgentNotFound = "未安装"
	m.StatusAIGenerating = "正在生成提交信息..."
	m.StatusAIGenerated = "已生成提交信息 (%s)"
	m.ErrGHRemoteReq = "需要 GitHub 账号和远程仓库"
	return m
}

func esMessages() I18n {
	m := enMessages()
	m.Lang = "es"
	m.ModalGHTitle = "Cuenta de GitHub y acceso por dispositivo"
	m.ModalGHSignedIn = "● Sesión iniciada en GitHub"
	m.ModalGHCodePrompt = "Introduce este código de un solo uso en GitHub para autorizar SparkleGit:"
	m.ModalGHWaiting = "Esperando la autorización de GitHub…"
	m.ModalGHNoClientID = "Aún no se ha configurado el ID de cliente de la aplicación OAuth de GitHub."
	m.ModalGHClientHint1 = "Crea una aplicación OAuth gratuita en github.com/settings/developers"
	m.ModalGHClientHint2 = "con «Enable Device Flow» activado, o define SPARKLEGIT_GITHUB_CLIENT_ID."
	m.ModalGHClientLabel = "ID de cliente:"
	m.ModalQLTabLocal = "1. Explorador de carpetas"
	m.ModalQLTabGitHub = "2. Clonar de GitHub"
	m.ModalBranchTitle = "Crear rama"
	m.ModalStashTitle = "Guardar en stash"
	m.ModalPRTitle = "Crear pull request"
	m.BtnQuick = "Abrir"
	m.BtnBranch = "Rama"
	m.BtnTheme = "Tema"
	m.BtnSettings = "Ajustes"
	m.BtnLogin = "Entrar"
	m.NoRepo = "Sin repositorio"
	m.SidebarTabGit = "Git"
	m.SidebarTabFiles = "Archivos"
	m.LocalChanges = "Cambios locales"
	m.AllCommits = "Todos los commits"
	m.FileExplorer = "Archivos"
	m.FilterPrompt = "Filtrar commits..."
	m.SecBranches = "Ramas"
	m.SecRemotes = "Remotos"
	m.SecTags = "Etiquetas"
	m.ColGraphMsg = "Grafo / Mensaje"
	m.ColAuthor = "Autor"
	m.ColDate = "Fecha"
	m.FilesHeader = "Explorador de archivos"
	m.TabCommit = "Commit"
	m.TabChanges = "Cambios"
	m.SegUnstaged = "Sin prep. (%d)"
	m.SegStaged = "Preparados (%d)"
	m.TabChangedFiles = "Archivos"
	m.TabFileTree = "Árbol"
	m.ChangedFilesSummary = "%d archivos cambiados"
	m.WelcomeSubtitle = "Cliente TUI rápido de Git y GitHub"
	m.WelcomeQuickActions = "Acciones rápidas"
	m.WelcomeOpenLocal = "Abrir repositorio (Explorador)..."
	m.WelcomeCloneGH = "Clonar desde GitHub..."
	m.WelcomeInitHere = "Inicializar Git aquí"
	m.WelcomeTheme = "Cambiar tema"
	m.WelcomeTransparent = "Fondo transparente"
	m.WelcomeDevFolder = "Carpeta de desarrollo..."
	m.WelcomeSetDevFolder = "[s] Fijar carpeta dev"
	m.WelcomeWorkspaceHdr = "Carpeta dev: %s (%d)"
	m.WelcomeLanguage = "Idioma"
	m.WelcomeQuit = "Salir"
	m.WelcomeRecent = "Repositorios recientes"
	m.WelcomeNearby = "Repositorios cercanos"
	m.ModalThemeTitle = "Seleccionar tema (Vista previa)"
	m.ModalLangTitle = "Seleccionar idioma"
	m.StatusReady = "Listo"
	m.DetailWorkingDiff = "Diff local"
	m.DetailDiffPrefix = "Diff: "
	m.DetailPreviewPrefix = "Vista previa: "
	m.SelectChangedFile = "Selecciona un archivo modificado para ver su diff."
	m.ConfirmCancelBtn = "Cancelar"
	m.ConfirmConfirmBtn = "Confirmar"
	m.ConfirmHints = "[←/→/Tab] Elegir   [y/Enter] Confirmar   [n/Esc] Cancelar"
	m.ConfirmDiscardTitle = "Descartar cambios locales"
	m.ConfirmDiscardMsg = "¿Descartar permanentemente los cambios sin confirmar de:\n%s\n\nEsta acción no se puede deshacer."
	m.ConfirmDeleteBranchTitle = "Eliminar rama"
	m.ConfirmDeleteBranchMsg = "¿Eliminar la rama local '%s'?"
	m.ConfirmForceDeleteBranchMsg = "¿Forzar la eliminación de la rama local '%s' (-D)?"
	m.ErrDeleteCurrentBranch = "No se puede eliminar la rama actual."
	m.ConfirmStashDropTitle = "Eliminar stash"
	m.ConfirmStashDropMsg = "¿Eliminar permanentemente %s (%s)?\n\nNo se podrá recuperar."
	m.ConfirmCheckoutTitle = "Cambiar de referencia"
	m.ConfirmCheckoutMsg = "¿Cambiar HEAD a '%s'?"
	m.ConfirmDirtyWarning = "Aviso: Tienes %d cambio(s) local(es) sin confirmar que pueden causar conflictos."
	m.ConfirmStashPopTitle = "Aplicar y eliminar stash (Pop)"
	m.ConfirmStashPopMsg = "¿Aplicar y eliminar %s (%s)?\n\nPueden ocurrir conflictos si hay cambios superpuestos."
	m.ConfirmPullTitle = "Pull desde remoto"
	m.ConfirmPullMsg = "¿Traer los últimos cambios remotos a '%s'?"
	m.ConfirmPushTitle = "Push al remoto"
	m.ConfirmPushMsg = "¿Enviar los commits locales de '%s' al repositorio remoto?"
	m.ConfirmAmendTitle = "Enmendar último commit (Amend)"
	m.ConfirmAmendMsg = "¿Reescribir el último commit con los cambios preparados?\n\nEvita enmendar commits ya enviados a un remoto compartido."
	m.ConfirmInitTitle = "Inicializar repositorio Git"
	m.ConfirmInitMsg = "¿Inicializar un nuevo repositorio Git en:\n%s"
	m.ConfirmSignOutTitle = "Cerrar sesión en GitHub"
	m.ConfirmSignOutMsg = "¿Cerrar sesión de @%s y borrar el token OAuth guardado?"
	m.ConfirmQuitTitle = "Salir de SparkleGit"
	m.ConfirmQuitMsg = "¿Deseas salir de SparkleGit?"
	m.StatusSignedOut = "Sesión cerrada en GitHub"
	m.BtnClose = "Cerrar"
	m.BtnCreate = "Crear"
	m.BtnSave = "Guardar"
	m.BtnApply = "Aplicar"
	m.BtnSignOut = "Cerrar sesión"
	m.BtnClone = "Clonar"
	m.Issues = "Incidencias"
	m.IssueHeader = "Incidencias (%s)"
	m.IssueNoRemote = "No se detectó remoto de GitHub para este repositorio."
	m.IssueNeedLogin = "Inicia sesión en GitHub (pulsa L) para ver y crear incidencias."
	m.IssueNone = "No hay incidencias. Pulsa 'n' para crear una o 'r' para actualizar."
	m.SelectIssue = "Selecciona una incidencia para ver los detalles."
	m.MetaLabels = "Etiquetas:"
	m.MetaComments = "Comentarios:"
	m.ModalIssueTitle = "Crear incidencia en GitHub"
	m.ModalIssueTitleLabel = "Título:"
	m.ModalIssueBodyLabel = "Descripción:"
	m.ModalIssueHints = "[Tab] Siguiente campo   [Ctrl+S] Crear   [Esc] Cancelar"
	m.CtxCloseTab = "Cerrar pestaña"
	m.CtxOpenRepoGH = "Abrir repo en GitHub"
	m.CtxCheckoutBranch = "Cambiar a %s"
	m.CtxCreateBranch = "Crear nueva rama..."
	m.CtxDeleteBranch = "Eliminar rama"
	m.CtxOpenGH = "Abrir en GitHub"
	m.CtxJumpToCommit = "Ir al commit"
	m.CtxCheckoutTag = "Cambiar a tag %s"
	m.CtxPopStash = "Aplicar stash (Pop)"
	m.CtxDropStash = "Eliminar stash (Drop)"
	m.CtxCopySHA = "Copiar SHA del commit"
	m.CtxCreateBranchAt = "Crear rama aquí..."
	m.CtxCheckoutCommit = "Cambiar a este commit"
	m.CtxOpenCommitGH = "Abrir commit en GitHub"
	m.CtxStageFile = "Preparar archivo"
	m.CtxUnstageFile = "Quitar de preparados"
	m.CtxDiscardChanges = "Descartar cambios"
	m.PushModalTitle = "Push"
	m.PushTargetLabel = "Destino:"
	m.PushModeNormal = "Push normal"
	m.PushModeTagsOnly = "Solo tags (--tags)"
	m.PushOptForce = "Push forzado (--force-with-lease)"
	m.PushOptTags = "Incluir tags (--tags)"
	m.PushForceWarn = "El push forzado reescribe el historial remoto de esta rama."
	m.FooterCommits = "%d commits"
	m.ListActionsHint = "[n] Nuevo  [o] Abrir  [r] Actualizar"
	m.OpenHint = "[o] Abrir"
	m.ComposerHint = "[Ctrl+S] Commit  [Alt+A] Amend  [S] Stash"
	m.WelcomeBrowseHintR = "[s] Dev · [Bksp] Subir"
	m.MetaState = "Estado:"
	m.MetaBranches = "Ramas:"
	m.StateOpen = "ABIERTO"
	m.StateClosed = "CERRADO"
	m.StateDraft = "BORRADOR"
	m.NoDescription = "(sin descripción)"
	m.LoadingImage = "Cargando vista previa de imagen..."
	m.ImagePreviewErr = "(Error al previsualizar imagen: %v)"
	m.FileTruncated = "... (truncado a 256 KiB)"
	m.BtnImageLink = "+ Enlace imagen"
	m.HintImageLink = "[Ctrl+I] Imagen"
	m.NoThemes = "No hay temas disponibles."
	m.StatusFetching = "Obteniendo cambios..."
	m.StatusPulling = "Haciendo pull..."
	m.StatusPushing = "Haciendo push..."
	m.StatusOpening = "Abriendo %s..."
	m.StatusCloning = "Clonando %s..."
	m.StatusCopiedSHA = "SHA copiado: %s"
	m.StatusOpenedURL = "Abierto %s"
	m.StatusNotGitRepo = "No es un repositorio Git"
	m.StatusDevFolderSet = "Carpeta dev: %s"
	m.ErrCommitEmpty = "El resumen del commit no puede estar vacío"
	m.ErrPRTitleReq = "El título del PR es obligatorio"
	m.ErrIssueTitleReq = "El título de la incidencia es obligatorio"
	m.ModalGHOpenSetup = "↗ Abrir creación de GitHub OAuth App"
	m.ModalGHStartLogin = "Iniciar sesión"
	m.ModalGHCopyCode = "❐ Copiar código"
	m.ModalGHOpenDevice = "↗ Abrir navegador"
	m.StatusCopiedCode = "Código copiado: %s"
	m.ModalSettingsTitle = "Ajustes"
	m.SettingLayout = "Diseño"
	m.SettingRandomTheme = "Tema aleatorio (Día/Noche)"
	m.SettingShowWelcome = "Mostrar bienvenida al iniciar"
	m.SettingAutoUpdate = "Buscar actualizaciones"
	m.SettingCheckNow = "Comprobar"
	m.SettingChecking = "Comprobando…"
	m.SettingUpdateAction = "Actualizar"
	m.SettingUpdating = "Actualizando…"
	m.SettingAutoFetch = "Auto-Fetch"
	m.SettingAutoFetchOff = "Desactivado"
	m.SettingAutoFetchEvery = "Cada %dm"
	m.SettingUpdateAvail = "Actualización: %s"
	m.SettingUpdateOpen = "Abrir ↗"
	m.SettingUpdateBrew = "Actualizar a %s (Homebrew)"
	m.SettingUpdateBrewRunning = "Actualizando vía Homebrew..."
	m.SettingUpdateDone = "Actualizado a %s · Reiniciar"
	m.SettingUpdateDoneNoVer = "Actualización lista · Reiniciar"
	m.StatusUpdatingBrew = "Actualizando vía Homebrew..."
	m.StatusUpdateComplete = "✓ Actualizado a %s — haz clic en Reiniciar"
	m.StatusUpdateCompleteNoVer = "✓ Actualización lista — haz clic en Reiniciar"
	m.StatusUpToDate = "✓ Actualizado (%s)"
	m.StatusUpdateCheckFailed = "Error al buscar actualizaciones"
	m.BtnRestart = "Reiniciar"
	m.TooltipRestart = "Reiniciar SparkleGit para aplicar la actualización"
	m.LayoutVertical = "División vertical"
	m.LayoutHorizontal = "División horizontal"
	m.SettingGitHub = "Cuenta GitHub"
	m.SettingAIAgent = "Agente IA"
	m.ModalAgentTitle = "Agente IA"
	m.SettingAIModel = "Modelo IA"
	m.ModalModelTitle = "Modelo IA"
	m.ModelDefault = "Predeterminado"
	m.ModelsLoading = "Cargando modelos..."
	m.BtnAIGenerate = "✦ Redactar"
	m.AgentAuto = "Auto (primero disponible)"
	m.AgentOff = "Desactivado"
	m.AgentInstalled = "instalado"
	m.AgentNotFound = "no instalado"
	m.StatusAIGenerating = "Generando mensaje de commit..."
	m.StatusAIGenerated = "Mensaje de commit generado (%s)"
	m.ErrGHRemoteReq = "Se requiere cuenta de GitHub y remoto"
	return m
}

func frMessages() I18n {
	m := enMessages()
	m.Lang = "fr"
	m.ModalGHTitle = "Compte GitHub et connexion par code appareil"
	m.ModalGHSignedIn = "● Connexion à GitHub établie"
	m.ModalGHCodePrompt = "Saisissez ce code à usage unique sur GitHub pour autoriser SparkleGit :"
	m.ModalGHWaiting = "En attente de l’autorisation de GitHub…"
	m.ModalGHNoClientID = "L’identifiant client de l’application OAuth GitHub n’est pas configuré."
	m.ModalGHClientHint1 = "Créez une application OAuth gratuite sur github.com/settings/developers"
	m.ModalGHClientHint2 = "avec « Enable Device Flow » activé, ou définissez SPARKLEGIT_GITHUB_CLIENT_ID."
	m.ModalGHClientLabel = "Identifiant client :"
	m.ModalQLTabLocal = "1. Explorateur de dossiers"
	m.ModalQLTabGitHub = "2. Cloner depuis GitHub"
	m.ModalBranchTitle = "Créer une branche"
	m.ModalStashTitle = "Remiser les changements"
	m.ModalPRTitle = "Créer une pull request"
	m.BtnQuick = "Ouvrir"
	m.BtnBranch = "Branche"
	m.BtnTheme = "Thème"
	m.BtnSettings = "Paramètres"
	m.BtnLogin = "Connexion"
	m.NoRepo = "Aucun dépôt"
	m.SidebarTabGit = "Git"
	m.SidebarTabFiles = "Fichiers"
	m.LocalChanges = "Modifications"
	m.AllCommits = "Tous les commits"
	m.FileExplorer = "Fichiers"
	m.FilterPrompt = "Filtrer les commits..."
	m.SecBranches = "Branches"
	m.SecRemotes = "Distants"
	m.SecTags = "Étiquettes"
	m.ColGraphMsg = "Graphe / Message"
	m.ColAuthor = "Auteur"
	m.ColDate = "Date"
	m.FilesHeader = "Explorateur de fichiers"
	m.TabCommit = "Commit"
	m.TabChanges = "Diff"
	m.SegUnstaged = "Modifiés (%d)"
	m.SegStaged = "Indexés (%d)"
	m.TabChangedFiles = "Fichiers"
	m.TabFileTree = "Arborescence"
	m.ChangedFilesSummary = "%d fichiers modifiés"
	m.WelcomeSubtitle = "Client TUI Git & GitHub rapide"
	m.WelcomeQuickActions = "Actions rapides"
	m.WelcomeOpenLocal = "Ouvrir un dépôt (Explorateur)..."
	m.WelcomeCloneGH = "Cloner depuis GitHub..."
	m.WelcomeInitHere = "Initialiser Git ici"
	m.WelcomeTheme = "Changer de thème"
	m.WelcomeTransparent = "Fond transparent"
	m.WelcomeDevFolder = "Dossier de travail..."
	m.WelcomeSetDevFolder = "[s] Définir dossier dev"
	m.WelcomeWorkspaceHdr = "Dossier dev: %s (%d)"
	m.WelcomeLanguage = "Langue"
	m.WelcomeQuit = "Quitter"
	m.WelcomeRecent = "Dépôts récents"
	m.WelcomeNearby = "Dépôts à proximité"
	m.ModalThemeTitle = "Choisir un thème (Aperçu)"
	m.ModalLangTitle = "Choisir la langue"
	m.StatusReady = "Prêt"
	m.DetailWorkingDiff = "Diff local"
	m.DetailDiffPrefix = "Diff : "
	m.DetailPreviewPrefix = "Aperçu : "
	m.SelectChangedFile = "Sélectionnez un fichier modifié pour voir son diff."
	m.ConfirmCancelBtn = "Annuler"
	m.ConfirmConfirmBtn = "Confirmer"
	m.ConfirmHints = "[←/→/Tab] Choisir   [y/Enter] Confirmer   [n/Esc] Annuler"
	m.ConfirmDiscardTitle = "Annuler les modifications"
	m.ConfirmDiscardMsg = "Supprimer définitivement les modifications non validées de :\n%s\n\nCette action est irréversible."
	m.ConfirmDeleteBranchTitle = "Supprimer la branche"
	m.ConfirmDeleteBranchMsg = "Supprimer la branche locale '%s' ?"
	m.ConfirmForceDeleteBranchMsg = "Forcer la suppression de la branche '%s' (-D) ?"
	m.ErrDeleteCurrentBranch = "Impossible de supprimer la branche active."
	m.ConfirmStashDropTitle = "Supprimer le stash"
	m.ConfirmStashDropMsg = "Supprimer définitivement %s (%s) ?\n\nCette entrée sera perdue."
	m.ConfirmCheckoutTitle = "Changer de référence"
	m.ConfirmCheckoutMsg = "Basculer HEAD vers '%s' ?"
	m.ConfirmDirtyWarning = "Attention : %d modification(s) locale(s) non validée(s) pourraient entrer en conflit."
	m.ConfirmStashPopTitle = "Appliquer le stash (Pop)"
	m.ConfirmStashPopMsg = "Appliquer et retirer %s (%s) ?\n\nDes conflits peuvent survenir en cas de chevauchement."
	m.ConfirmPullTitle = "Pull depuis le distant"
	m.ConfirmPullMsg = "Récupérer les derniers commits distants dans '%s' ?"
	m.ConfirmPushTitle = "Push vers le distant"
	m.ConfirmPushMsg = "Pousser les commits locaux de '%s' vers le dépôt distant ?"
	m.ConfirmAmendTitle = "Amender le dernier commit"
	m.ConfirmAmendMsg = "Réécrire le dernier commit avec vos modifications indexées ?\n\nÉvitez d'amender des commits déjà poussés."
	m.ConfirmInitTitle = "Initialiser un dépôt Git"
	m.ConfirmInitMsg = "Initialiser un nouveau dépôt Git dans :\n%s"
	m.ConfirmSignOutTitle = "Déconnexion de GitHub"
	m.ConfirmSignOutMsg = "Déconnecter @%s et supprimer le jeton OAuth enregistré ?"
	m.ConfirmQuitTitle = "Quitter SparkleGit"
	m.ConfirmQuitMsg = "Voulez-vous quitter SparkleGit ?"
	m.StatusSignedOut = "Déconnecté de GitHub"
	m.BtnClose = "Fermer"
	m.BtnCreate = "Créer"
	m.BtnSave = "Enregistrer"
	m.BtnApply = "Appliquer"
	m.BtnSignOut = "Déconnexion"
	m.BtnClone = "Cloner"
	m.Issues = "Tickets"
	m.IssueHeader = "Tickets (%s)"
	m.IssueNoRemote = "Aucun dépôt distant GitHub détecté."
	m.IssueNeedLogin = "Connectez-vous à GitHub (touche L) pour voir et créer des tickets."
	m.IssueNone = "Aucun ticket. Appuyez sur 'n' pour créer ou 'r' pour actualiser."
	m.SelectIssue = "Sélectionnez un ticket pour voir les détails."
	m.MetaLabels = "Étiquettes :"
	m.MetaComments = "Commentaires :"
	m.ModalIssueTitle = "Créer un ticket GitHub"
	m.ModalIssueTitleLabel = "Titre :"
	m.ModalIssueBodyLabel = "Description :"
	m.ModalIssueHints = "[Tab] Champ suivant   [Ctrl+S] Créer   [Esc] Annuler"
	m.CtxCloseTab = "Fermer l'onglet"
	m.CtxOpenRepoGH = "Ouvrir le dépôt sur GitHub"
	m.CtxCheckoutBranch = "Basculer vers %s"
	m.CtxCreateBranch = "Créer une branche..."
	m.CtxDeleteBranch = "Supprimer la branche"
	m.CtxOpenGH = "Ouvrir sur GitHub"
	m.CtxJumpToCommit = "Aller au commit"
	m.CtxCheckoutTag = "Basculer vers le tag %s"
	m.CtxPopStash = "Appliquer le stash (Pop)"
	m.CtxDropStash = "Supprimer le stash (Drop)"
	m.CtxCopySHA = "Copier le SHA"
	m.CtxCreateBranchAt = "Créer une branche ici..."
	m.CtxCheckoutCommit = "Basculer sur ce commit"
	m.CtxOpenCommitGH = "Ouvrir le commit sur GitHub"
	m.CtxStageFile = "Indexer le fichier"
	m.CtxUnstageFile = "Désindexer le fichier"
	m.CtxDiscardChanges = "Annuler les modifications"
	m.PushModalTitle = "Push"
	m.PushTargetLabel = "Cible :"
	m.PushModeNormal = "Push normal"
	m.PushModeTagsOnly = "Tags uniquement (--tags)"
	m.PushOptForce = "Push forcé (--force-with-lease)"
	m.PushOptTags = "Inclure les tags (--tags)"
	m.PushForceWarn = "Le push forcé réécrit l'historique distant de cette branche."
	m.FooterCommits = "%d commits"
	m.ListActionsHint = "[n] Nouveau  [o] Ouvrir  [r] Actualiser"
	m.OpenHint = "[o] Ouvrir"
	m.ComposerHint = "[Ctrl+S] Commit  [Alt+A] Amend  [S] Stash"
	m.WelcomeBrowseHintR = "[s] Dev · [Bksp] Parent"
	m.MetaState = "État :"
	m.MetaBranches = "Branches :"
	m.StateOpen = "OUVERT"
	m.StateClosed = "FERMÉ"
	m.StateDraft = "BROUILLON"
	m.NoDescription = "(aucune description)"
	m.LoadingImage = "Chargement de l'aperçu d'image..."
	m.ImagePreviewErr = "(Échec de l'aperçu : %v)"
	m.FileTruncated = "... (tronqué à 256 Kio)"
	m.BtnImageLink = "+ Lien image"
	m.HintImageLink = "[Ctrl+I] Image"
	m.NoThemes = "Aucun thème disponible."
	m.StatusFetching = "Récupération..."
	m.StatusPulling = "Pull en cours..."
	m.StatusPushing = "Push en cours..."
	m.StatusOpening = "Ouverture de %s..."
	m.StatusCloning = "Clonage de %s..."
	m.StatusCopiedSHA = "SHA copié : %s"
	m.StatusOpenedURL = "Ouvert : %s"
	m.StatusNotGitRepo = "N'est pas un dépôt Git"
	m.StatusDevFolderSet = "Dossier dev : %s"
	m.ErrCommitEmpty = "Le titre du commit est requis"
	m.ErrPRTitleReq = "Le titre de la PR est requis"
	m.ErrIssueTitleReq = "Le titre du ticket est requis"
	m.ModalGHOpenSetup = "↗ Créer une OAuth App GitHub"
	m.ModalGHStartLogin = "Se connecter"
	m.ModalGHCopyCode = "❐ Copier le code"
	m.ModalGHOpenDevice = "↗ Ouvrir le navigateur"
	m.StatusCopiedCode = "Code copié : %s"
	m.ModalSettingsTitle = "Paramètres"
	m.SettingLayout = "Disposition"
	m.SettingRandomTheme = "Thème aléatoire (Jour/Nuit)"
	m.SettingShowWelcome = "Afficher l'accueil au démarrage"
	m.SettingAutoUpdate = "Mises à jour auto"
	m.SettingCheckNow = "Vérifier"
	m.SettingChecking = "Vérification…"
	m.SettingUpdateAction = "Mettre à jour"
	m.SettingUpdating = "Mise à jour…"
	m.SettingAutoFetch = "Auto-Fetch"
	m.SettingAutoFetchOff = "Désactivé"
	m.SettingAutoFetchEvery = "Toutes les %dm"
	m.SettingUpdateAvail = "Mise à jour : %s"
	m.SettingUpdateOpen = "Ouvrir ↗"
	m.SettingUpdateBrew = "Mettre à jour %s (Homebrew)"
	m.SettingUpdateBrewRunning = "Mise à jour via Homebrew..."
	m.SettingUpdateDone = "Mis à jour %s · Redémarrer"
	m.SettingUpdateDoneNoVer = "Mise à jour prête · Redémarrer"
	m.StatusUpdatingBrew = "Mise à jour via Homebrew..."
	m.StatusUpdateComplete = "✓ Mis à jour vers %s — cliquez sur Redémarrer"
	m.StatusUpdateCompleteNoVer = "✓ Mise à jour prête — cliquez sur Redémarrer"
	m.StatusUpToDate = "✓ À jour (%s)"
	m.StatusUpdateCheckFailed = "Échec de vérification des mises à jour"
	m.BtnRestart = "Redémarrer"
	m.TooltipRestart = "Redémarrer SparkleGit pour appliquer la mise à jour"
	m.LayoutVertical = "Vue verticale"
	m.LayoutHorizontal = "Vue horizontale"
	m.SettingGitHub = "Compte GitHub"
	m.SettingAIAgent = "Agent IA"
	m.ModalAgentTitle = "Agent IA"
	m.SettingAIModel = "Modèle IA"
	m.ModalModelTitle = "Modèle IA"
	m.ModelDefault = "Par défaut"
	m.ModelsLoading = "Chargement des modèles..."
	m.BtnAIGenerate = "✦ Rédiger"
	m.AgentAuto = "Auto (premier dispo)"
	m.AgentOff = "Désactivé"
	m.AgentInstalled = "installé"
	m.AgentNotFound = "non installé"
	m.StatusAIGenerating = "Génération du message de commit..."
	m.StatusAIGenerated = "Message de commit généré (%s)"
	m.ErrGHRemoteReq = "Compte GitHub et dépôt distant requis"
	return m
}

func deMessages() I18n {
	m := enMessages()
	m.Lang = "de"
	m.ModalGHTitle = "GitHub-Konto und Geräteanmeldung"
	m.ModalGHSignedIn = "● Bei GitHub angemeldet"
	m.ModalGHCodePrompt = "Diesen Einmalcode auf GitHub eingeben, um SparkleGit zu autorisieren:"
	m.ModalGHWaiting = "Warten auf GitHub-Autorisierung…"
	m.ModalGHNoClientID = "Die Client-ID der GitHub-OAuth-App ist noch nicht festgelegt."
	m.ModalGHClientHint1 = "Eine kostenlose OAuth-App auf github.com/settings/developers erstellen"
	m.ModalGHClientHint2 = "und „Enable Device Flow“ aktivieren oder SPARKLEGIT_GITHUB_CLIENT_ID setzen."
	m.ModalGHClientLabel = "Client-ID:"
	m.ModalQLTabLocal = "1. Ordner-Browser"
	m.ModalQLTabGitHub = "2. Von GitHub klonen"
	m.ModalBranchTitle = "Branch erstellen"
	m.ModalStashTitle = "Änderungen stashen"
	m.ModalPRTitle = "Pull Request erstellen"
	m.BtnQuick = "Öffnen"
	m.BtnTheme = "Design"
	m.BtnSettings = "Einstellungen"
	m.BtnLogin = "Anmelden"
	m.NoRepo = "Kein Repository"
	m.SidebarTabGit = "Git"
	m.SidebarTabFiles = "Dateien"
	m.LocalChanges = "Lokale Änderungen"
	m.AllCommits = "Alle Commits"
	m.FileExplorer = "Dateien"
	m.FilterPrompt = "Commits filtern..."
	m.SecBranches = "Branches"
	m.SecRemotes = "Remotes"
	m.SecTags = "Tags"
	m.ColGraphMsg = "Graph / Nachricht"
	m.ColAuthor = "Autor"
	m.ColDate = "Datum"
	m.FilesHeader = "Datei-Explorer"
	m.TabCommit = "Commit"
	m.TabChanges = "Änderungen"
	m.TabFileTree = "Dateibaum"
	m.WelcomeSubtitle = "Schneller Git- & GitHub-Terminal-Client"
	m.WelcomeQuickActions = "Schnellaktionen"
	m.WelcomeOpenLocal = "Repository öffnen (Explorer)..."
	m.WelcomeCloneGH = "Von GitHub klonen..."
	m.WelcomeInitHere = "Git hier initialisieren"
	m.WelcomeTheme = "Design wechseln"
	m.WelcomeTransparent = "Transparenter Hintergrund"
	m.WelcomeDevFolder = "Entwicklungsordner..."
	m.WelcomeSetDevFolder = "[s] Als Dev-Ordner"
	m.WelcomeWorkspaceHdr = "Dev-Ordner: %s (%d)"
	m.WelcomeLanguage = "Sprache"
	m.WelcomeQuit = "Beenden"
	m.WelcomeRecent = "Letzte Repositories"
	m.WelcomeNearby = "Repositories in der Nähe"
	m.ModalThemeTitle = "Design wählen (Live-Vorschau)"
	m.ModalLangTitle = "Sprache wählen"
	m.StatusReady = "Bereit"
	m.DetailWorkingDiff = "Lokaler Diff"
	m.DetailDiffPrefix = "Diff: "
	m.DetailPreviewPrefix = "Vorschau: "
	m.SelectChangedFile = "Geänderte Datei auswählen, um den Diff anzuzeigen."
	m.ConfirmCancelBtn = "Abbrechen"
	m.ConfirmConfirmBtn = "Bestätigen"
	m.ConfirmHints = "[←/→/Tab] Wählen   [y/Enter] Bestätigen   [n/Esc] Abbrechen"
	m.ConfirmDiscardTitle = "Änderungen verwerfen"
	m.ConfirmDiscardMsg = "Ungesicherte Änderungen endgültig verwerfen:\n%s\n\nDieser Vorgang kann nicht rückgängig gemacht werden."
	m.ConfirmDeleteBranchTitle = "Branch löschen"
	m.ConfirmDeleteBranchMsg = "Lokalen Branch '%s' löschen?"
	m.ConfirmForceDeleteBranchMsg = "Lokalen Branch '%s' zwangsweise löschen (-D)?"
	m.ErrDeleteCurrentBranch = "Der aktuell ausgecheckte Branch kann nicht gelöscht werden."
	m.ConfirmStashDropTitle = "Stash verwerfen"
	m.ConfirmStashDropMsg = "%s (%s) endgültig löschen?\n\nDieser Stash geht unwiderruflich verloren."
	m.ConfirmCheckoutTitle = "Referenz auschecken"
	m.ConfirmCheckoutMsg = "Zu '%s' wechseln?"
	m.ConfirmDirtyWarning = "Warnung: %d ungesicherte lokale Änderung(en) können zu Konflikten führen."
	m.ConfirmStashPopTitle = "Stash anwenden (Pop)"
	m.ConfirmStashPopMsg = "%s (%s) anwenden und entfernen?\n\nBei Überschneidungen können Merge-Konflikte auftreten."
	m.ConfirmPullTitle = "Von Remote pullen"
	m.ConfirmPullMsg = "Neueste Änderungen von Remote in '%s' pullen?"
	m.ConfirmPushTitle = "Zu Remote pushen"
	m.ConfirmPushMsg = "Lokale Commits auf '%s' zum Remote-Repository pushen?"
	m.ConfirmAmendTitle = "Letzten Commit ändern (Amend)"
	m.ConfirmAmendMsg = "Den letzten Commit mit den vorgemerkten Änderungen überschreiben?\n\nBereits gepushte Commits sollten nicht geändert werden."
	m.ConfirmInitTitle = "Git-Repository initialisieren"
	m.ConfirmInitMsg = "Neues Git-Repository initialisieren in:\n%s"
	m.ConfirmSignOutTitle = "Von GitHub abmelden"
	m.ConfirmSignOutMsg = "Von @%s abmelden und gespeichertes OAuth-Token löschen?"
	m.ConfirmQuitTitle = "SparkleGit beenden"
	m.ConfirmQuitMsg = "Möchtest du SparkleGit beenden?"
	m.StatusSignedOut = "Von GitHub abgemeldet"
	m.BtnClose = "Schließen"
	m.BtnCreate = "Erstellen"
	m.BtnSave = "Speichern"
	m.BtnApply = "Anwenden"
	m.BtnSignOut = "Abmelden"
	m.BtnClone = "Klonen"
	m.Issues = "Issues"
	m.IssueHeader = "Issues (%s)"
	m.IssueNoRemote = "Kein GitHub-Remote für dieses Repository gefunden."
	m.IssueNeedLogin = "Bei GitHub anmelden (Taste L), um Issues anzuzeigen und zu erstellen."
	m.IssueNone = "Keine Issues gefunden. 'n' zum Erstellen oder 'r' zum Aktualisieren."
	m.SelectIssue = "Issue auswählen, um Details anzuzeigen."
	m.MetaLabels = "Labels:"
	m.MetaComments = "Kommentare:"
	m.ModalIssueTitle = "GitHub-Issue erstellen"
	m.ModalIssueTitleLabel = "Titel:"
	m.ModalIssueBodyLabel = "Beschreibung:"
	m.ModalIssueHints = "[Tab] Nächstes Feld   [Ctrl+S] Erstellen   [Esc] Abbrechen"
	m.CtxCloseTab = "Tab schließen"
	m.CtxOpenRepoGH = "Repo auf GitHub öffnen"
	m.CtxCheckoutBranch = "%s auschecken"
	m.CtxCreateBranch = "Neuen Branch erstellen..."
	m.CtxDeleteBranch = "Branch löschen"
	m.CtxOpenGH = "Auf GitHub öffnen"
	m.CtxJumpToCommit = "Zum Commit springen"
	m.CtxCheckoutTag = "Tag %s auschecken"
	m.CtxPopStash = "Stash anwenden (Pop)"
	m.CtxDropStash = "Stash verwerfen (Drop)"
	m.CtxCopySHA = "Commit-SHA kopieren"
	m.CtxCreateBranchAt = "Branch hier erstellen..."
	m.CtxCheckoutCommit = "Commit auschecken"
	m.CtxOpenCommitGH = "Commit auf GitHub öffnen"
	m.CtxStageFile = "Datei stagen"
	m.CtxUnstageFile = "Unstagen"
	m.CtxDiscardChanges = "Änderungen verwerfen"
	m.PushModalTitle = "Push"
	m.PushTargetLabel = "Ziel:"
	m.PushModeNormal = "Normaler Push"
	m.PushModeTagsOnly = "Nur Tags (--tags)"
	m.PushOptForce = "Force Push (--force-with-lease)"
	m.PushOptTags = "Tags einschließen (--tags)"
	m.PushForceWarn = "Force Push überschreibt die Remote-Historie dieses Branches."
	m.FooterCommits = "%d Commits"
	m.ListActionsHint = "[n] Neu  [o] Öffnen  [r] Aktualisieren"
	m.OpenHint = "[o] Öffnen"
	m.ComposerHint = "[Ctrl+S] Commit  [Alt+A] Amend  [S] Stash"
	m.WelcomeBrowseHintR = "[s] Dev · [Bksp] Hoch"
	m.MetaState = "Status:"
	m.MetaBranches = "Branches:"
	m.StateOpen = "OFFEN"
	m.StateClosed = "GESCHLOSSEN"
	m.StateDraft = "ENTWURF"
	m.NoDescription = "(keine Beschreibung)"
	m.LoadingImage = "Bildvorschau wird geladen..."
	m.ImagePreviewErr = "(Bildvorschau fehlgeschlagen: %v)"
	m.FileTruncated = "... (bei 256 KiB gekürzt)"
	m.BtnImageLink = "+ Bild-Link"
	m.HintImageLink = "[Ctrl+I] Bild"
	m.NoThemes = "Keine Designs verfügbar."
	m.StatusFetching = "Rufe ab..."
	m.StatusPulling = "Pull läuft..."
	m.StatusPushing = "Push läuft..."
	m.StatusOpening = "Öffne %s..."
	m.StatusCloning = "Klone %s..."
	m.StatusCopiedSHA = "SHA kopiert: %s"
	m.StatusOpenedURL = "Geöffnet: %s"
	m.StatusNotGitRepo = "Kein Git-Repository"
	m.StatusDevFolderSet = "Dev-Ordner: %s"
	m.ErrCommitEmpty = "Commit-Titel darf nicht leer sein"
	m.ErrPRTitleReq = "PR-Titel erforderlich"
	m.ErrIssueTitleReq = "Issue-Titel erforderlich"
	m.ModalGHOpenSetup = "↗ GitHub OAuth-App erstellen"
	m.ModalGHStartLogin = "Anmeldung starten"
	m.ModalGHCopyCode = "❐ Code kopieren"
	m.ModalGHOpenDevice = "↗ Browser öffnen"
	m.StatusCopiedCode = "Code kopiert: %s"
	m.ModalSettingsTitle = "Einstellungen"
	m.SettingLayout = "Layout"
	m.SettingRandomTheme = "Zufälliges Design (Tag/Nacht)"
	m.SettingShowWelcome = "Willkommen beim Start anzeigen"
	m.SettingAutoUpdate = "Automatische Updates"
	m.SettingCheckNow = "Jetzt prüfen"
	m.SettingChecking = "Prüfe…"
	m.SettingUpdateAction = "Aktualisieren"
	m.SettingUpdating = "Aktualisiere…"
	m.SettingAutoFetch = "Auto-Fetch"
	m.SettingAutoFetchOff = "Aus"
	m.SettingAutoFetchEvery = "Alle %dm"
	m.SettingUpdateAvail = "Update verfügbar: %s"
	m.SettingUpdateOpen = "Öffnen ↗"
	m.SettingUpdateBrew = "Auf %s aktualisieren (Homebrew)"
	m.SettingUpdateBrewRunning = "Aktualisiere über Homebrew..."
	m.SettingUpdateDone = "Auf %s aktualisiert · Neustart"
	m.SettingUpdateDoneNoVer = "Update bereit · Neustart"
	m.StatusUpdatingBrew = "Aktualisiere über Homebrew..."
	m.StatusUpdateComplete = "✓ Auf %s aktualisiert — Neustart klicken"
	m.StatusUpdateCompleteNoVer = "✓ Update bereit — Neustart klicken"
	m.StatusUpToDate = "✓ Aktuell (%s)"
	m.StatusUpdateCheckFailed = "Update-Prüfung fehlgeschlagen"
	m.BtnRestart = "Neustart"
	m.TooltipRestart = "SparkleGit neu starten, um das Update anzuwenden"
	m.LayoutVertical = "Vertikal"
	m.LayoutHorizontal = "Horizontal"
	m.SettingGitHub = "GitHub-Konto"
	m.SettingAIAgent = "KI-Agent"
	m.ModalAgentTitle = "KI-Agent"
	m.SettingAIModel = "KI-Modell"
	m.ModalModelTitle = "KI-Modell"
	m.ModelDefault = "Standard"
	m.ModelsLoading = "Modelle werden geladen..."
	m.BtnAIGenerate = "✦ KI-Text"
	m.AgentAuto = "Auto (zuerst verfügbar)"
	m.AgentOff = "Aus"
	m.AgentInstalled = "installiert"
	m.AgentNotFound = "nicht installiert"
	m.StatusAIGenerating = "Commit-Nachricht wird erstellt..."
	m.StatusAIGenerated = "Commit-Nachricht erstellt (%s)"
	m.ErrGHRemoteReq = "GitHub-Konto und Remote erforderlich"
	m.SegUnstaged = "Geändert (%d)"
	m.SegStaged = "Vorgemerkt (%d)"
	m.TabChangedFiles = "Geändert"
	m.ChangedFilesSummary = "%d Dateien geändert"
	return m
}

func formatCompactRelTime(t time.Time, lang string) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	type unitSet struct {
		now, min, hr, day, wk, mo, yr string
	}
	u := unitSet{now: "now", min: "m", hr: "h", day: "d", wk: "w", mo: "mo", yr: "y"}
	switch lang {
	case "ko":
		u = unitSet{now: "방금", min: "분", hr: "시간", day: "일", wk: "주", mo: "개월", yr: "년"}
	case "ja":
		u = unitSet{now: "今", min: "分", hr: "時間", day: "日", wk: "週", mo: "ヶ月", yr: "年"}
	case "zh-CN":
		u = unitSet{now: "刚刚", min: "分", hr: "时", day: "天", wk: "周", mo: "月", yr: "年"}
	case "zh-TW":
		u = unitSet{now: "剛剛", min: "分", hr: "時", day: "天", wk: "週", mo: "月", yr: "年"}
	case "hi":
		u = unitSet{now: "अभी", min: "मि", hr: "घं", day: "दि", wk: "स", mo: "मा", yr: "व"}
	case "ar":
		u = unitSet{now: "الآن", min: "د", hr: "س", day: "ي", wk: "أ", mo: "ش", yr: "ع"}
	case "sw":
		u = unitSet{now: "sasa", min: "dk", hr: "saa", day: "sk", wk: "wk", mo: "mz", yr: "mw"}
	case "es":
		u = unitSet{now: "ahora", min: "m", hr: "h", day: "d", wk: "sem", mo: "mes", yr: "a"}
	case "pt":
		u = unitSet{now: "agora", min: "m", hr: "h", day: "d", wk: "sem", mo: "mês", yr: "a"}
	case "fr":
		u = unitSet{now: "maint.", min: "m", hr: "h", day: "j", wk: "sem", mo: "mois", yr: "a"}
	case "de":
		u = unitSet{now: "jetzt", min: "m", hr: "Std", day: "T", wk: "W", mo: "M", yr: "J"}
	case "ru":
		u = unitSet{now: "сейчас", min: "м", hr: "ч", day: "д", wk: "н", mo: "мес", yr: "г"}
	case "id":
		u = unitSet{now: "baru", min: "m", hr: "j", day: "h", wk: "mg", mo: "bl", yr: "th"}
	case "vi":
		u = unitSet{now: "vừa", min: "ph", hr: "g", day: "ng", wk: "t", mo: "th", yr: "n"}
	case "th":
		u = unitSet{now: "ตอนนี้", min: "น.", hr: "ชม.", day: "ว.", wk: "ส.", mo: "ด.", yr: "ป."}
	case "tr":
		u = unitSet{now: "şimdi", min: "dk", hr: "sa", day: "g", wk: "hf", mo: "ay", yr: "y"}
	case "it":
		u = unitSet{now: "ora", min: "m", hr: "h", day: "g", wk: "sett", mo: "mesi", yr: "a"}
	case "pl":
		u = unitSet{now: "teraz", min: "min", hr: "g", day: "d", wk: "tyg", mo: "mies", yr: "r"}
	case "nl":
		u = unitSet{now: "nu", min: "m", hr: "u", day: "d", wk: "w", mo: "mnd", yr: "j"}
	case "uk":
		u = unitSet{now: "зараз", min: "хв", hr: "год", day: "д", wk: "т", mo: "міс", yr: "р"}
	case "bn":
		u = unitSet{now: "এখন", min: "মি", hr: "ঘ", day: "দি", wk: "স", mo: "মা", yr: "ব"}
	case "ur":
		u = unitSet{now: "ابھی", min: "م", hr: "گھ", day: "د", wk: "ہ", mo: "ما", yr: "س"}
	case "fa":
		u = unitSet{now: "اکنون", min: "د", hr: "س", day: "ر", wk: "ه", mo: "م", yr: "س"}
	case "fil":
		u = unitSet{now: "ngayon", min: "m", hr: "o", day: "a", wk: "l", mo: "bw", yr: "t"}
	case "ms":
		u = unitSet{now: "kini", min: "m", hr: "j", day: "h", wk: "mg", mo: "bl", yr: "th"}
	case "ro":
		u = unitSet{now: "acum", min: "m", hr: "h", day: "z", wk: "săpt", mo: "luni", yr: "a"}
	case "el":
		u = unitSet{now: "τώρα", min: "λ", hr: "ώ", day: "η", wk: "εβδ", mo: "μήν", yr: "έτ"}
	case "cs":
		u = unitSet{now: "teď", min: "m", hr: "h", day: "d", wk: "t", mo: "měs", yr: "r"}
	case "sv":
		u = unitSet{now: "nu", min: "m", hr: "t", day: "d", wk: "v", mo: "mån", yr: "år"}
	case "am":
		u = unitSet{now: "አሁን", min: "ደ", hr: "ሰ", day: "ቀ", wk: "ሳ", mo: "ወ", yr: "ዓ"}
	case "ha":
		u = unitSet{now: "yanzu", min: "m", hr: "s", day: "r", wk: "mk", mo: "wt", yr: "sh"}
	case "yo":
		u = unitSet{now: "báyìí", min: "i", hr: "w", day: "ọ", wk: "ọs", mo: "oṣ", yr: "ọd"}
	case "ig":
		u = unitSet{now: "ugbu a", min: "n", hr: "k", day: "ụ", wk: "iz", mo: "ọn", yr: "af"}
	case "zu":
		u = unitSet{now: "manje", min: "mz", hr: "hr", day: "ns", wk: "vk", mo: "iny", yr: "uny"}
	case "so":
		u = unitSet{now: "hadda", min: "d", hr: "s", day: "m", wk: "t", mo: "b", yr: "sn"}
	case "my":
		u = unitSet{now: "ယခု", min: "မိ", hr: "နာ", day: "ရ", wk: "ပ", mo: "လ", yr: "နှ"}
	case "km":
		u = unitSet{now: "ឥឡូវ", min: "ន", hr: "ម៉", day: "ថ", wk: "ស", mo: "ខ", yr: "ឆ"}
	case "lo":
		u = unitSet{now: "ດຽວນີ້", min: "ນ", hr: "ຊມ", day: "ມ", wk: "ອທ", mo: "ດ", yr: "ປ"}
	}

	mins := int(d.Minutes())
	if mins < 1 {
		return u.now
	}
	if mins < 60 {
		return fmt.Sprintf("-%d%s", mins, u.min)
	}
	hrs := int(d.Hours())
	if hrs < 24 {
		return fmt.Sprintf("-%d%s", hrs, u.hr)
	}
	days := hrs / 24
	if days < 7 {
		return fmt.Sprintf("-%d%s", days, u.day)
	}
	if days < 30 {
		return fmt.Sprintf("-%d%s", days/7, u.wk)
	}
	if days < 365 {
		return fmt.Sprintf("-%d%s", max(1, days/30), u.mo)
	}
	return fmt.Sprintf("-%d%s", max(1, days/365), u.yr)
}
