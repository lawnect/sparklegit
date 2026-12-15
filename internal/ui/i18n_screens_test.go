package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/papership/sparklegit/internal/ai"
	"github.com/papership/sparklegit/internal/config"
)

// These screen catalogs have no English fallback. Require every entry even
// when a translation intentionally has the same spelling as the English one.
func TestScreenTranslationsCoverSupportedLanguages(t *testing.T) {
	for _, lang := range SupportedLanguages() {
		if lang.Code == "auto" {
			continue
		}
		tr := GetI18n(lang.Code)
		if tr.Lang != lang.Code {
			t.Fatalf("%s resolved to %s", lang.Code, tr.Lang)
		}
		for _, labels := range []any{tr.welcomeLabels, tr.authLabels, tr.helpLabels, tr.assistantLabels, tr.promptsLabels} {
			v := reflect.ValueOf(labels)
			for i := 0; i < v.NumField(); i++ {
				if strings.TrimSpace(v.Field(i).String()) == "" {
					t.Errorf("%s: missing %s", lang.Code, v.Type().Field(i).Name)
				}
			}
		}
	}
}

func TestRussianScreenTranslations(t *testing.T) {
	app := makeTestApp()
	app.SetLanguage("ru")
	app.Update(tea.WindowSizeMsg{Width: 160, Height: 46})
	check := func(screen, view string, labels ...string) {
		t.Helper()
		view = ansi.Strip(view)
		for _, label := range labels {
			if !strings.Contains(view, label) {
				t.Errorf("%s: missing %q\n%s", screen, label, view)
			}
		}
	}
	app.welcome.Active = true
	app.welcome.SortBy = "name"
	app.cfg.SetTelemetryEnabled(false)
	check("welcome", app.View(), "Открыть репозиторий", "Клонировать с GitHub", "Выбрать папку разработки",
		"Имя", "Анонимная статистика □", "↑/↓ Выбор · Enter Открыть · Tab Переключить · ? Справка · q Выход")

	app.openGitHubAuthModal()
	app.modal.AuthHasGHCLI = true
	check("sign-in", app.View(), "Быстрый вход", "Вход по коду OAuth", "Войти через GitHub CLI", "активный сеанс", "личный токен доступа", "Создать токен", "Войти с токеном", "Сменить способ")

	app.modal.Kind = ModalHelp
	check("help", app.View(), "Открыть стартовый экран / вернуться", "Проводник папок / Клонировать с GitHub", "Перейти к фильтру коммитов")

	app.welcome.Active = false
	app.closeModal()
	check("repository", app.View(), "Помощник", "Фильтр тегов")
	app.openAIHelperPanel()
	check("assistant", app.View(), "Новый чат", "Спросите о Git", "Задайте вопрос о Git", "Автозапуск", "Получи изменения")
	check("close tooltip", app.tooltipTextForAction("ai_helper:close"), "Закрыть [Esc]")
	app.aiChat.HistoryOpen = true
	app.aiChat.Sessions = nil
	check("chat history", app.View(), "Нет сохранённых чатов")
	app.closeAIHelperPanel()

	app.openAgentPickerModal()
	app.Update(aiModelsLoadedMsg{gen: app.modal.AgentModelsGen, models: []string{ai.ModelDefault}})
	check("agent picker", app.View(), "ИИ-агент", "Модель ИИ", "Авто (первый доступный)", "По умолчанию")
	app.openQuickLaunchModal()
	check("folder picker", app.View(), "По умолчанию", "Новая папка")
}

func TestSessionLanguageOverride(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LC_ALL", "en_US.UTF-8")
	app := makeTestApp() // saved preference is Korean
	if app.languageLabel() != "한국어" {
		t.Fatalf("initial language = %q, want 한국어", app.languageLabel())
	}
	for _, tc := range []struct{ input, choice string }{
		{"ko", "ko"}, {"ru", "ru"}, {"zh_Hant", "zh-TW"}, {"AUTO", "auto"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			app.SetLanguage(tc.input)
			app.openLangPickerModal()
			opt := SupportedLanguages()[app.modal.LangCursor]
			if opt.Code != tc.choice {
				t.Fatalf("picker opens on %s, want %s", opt.Code, tc.choice)
			}
			view := ansi.Strip(app.renderLangPickerModal(app.modalInnerWidthForKind()))
			if !strings.Contains(view, "✓ "+opt.NativeName) {
				t.Errorf("picker checkmark missing for %s", opt.Code)
			}
			want := LangNativeName(tc.choice)
			if !strings.Contains(ansi.Strip(app.renderSettingsModal(64)), want) {
				t.Errorf("settings missing language %q", want)
			}
			actions := strings.Join(app.renderWelcomeActionsCol(50, 14, 0, 0), "\n")
			if !strings.Contains(ansi.Strip(actions), want) {
				t.Errorf("welcome missing language %q", want)
			}
			if app.cfg.Language != "ko" {
				t.Errorf("override changed the saved preference to %q", app.cfg.Language)
			}
		})
	}
	app.SetLanguage("ru")
	app.ToggleTransparent(true) // Saving another preference must not persist the override.
	saved, err := config.Load()
	if err != nil || saved.Language != "ko" {
		t.Fatalf("expected saved Korean preference after session override, load error: %v", err)
	}
	app.openLangPickerModal()
	app.applyLangPicker(SupportedLanguages()[app.modal.LangCursor])
	saved, err = config.Load()
	if err != nil || saved.Language != "ru" {
		t.Fatalf("expected explicit selection to save Russian, load error: %v", err)
	}
}
