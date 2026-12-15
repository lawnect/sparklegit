package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestThemeFooterActionsFit(t *testing.T) {
	app := makeTestApp()
	app.modal.Kind = ModalThemePicker
	for _, lang := range SupportedLanguages() {
		app.tr = GetI18n(lang.Code)
		for _, width := range []int{48, 80, 160} {
			app.width = width
			inner := app.modalInnerWidthForKind()
			for _, transparent := range []bool{false, true} {
				app.transparent = transparent
				app.modal.RelHits = nil
				lines := strings.Split(app.renderThemePickerModal(inner), "\n")
				for id, label := range map[string]string{"theme:apply": app.tr.BtnApply, app.modalCancelHitID(): app.tr.ConfirmCancelBtn} {
					found := false
					for _, hit := range app.modal.RelHits {
						if hit.ID == id && hit.X2 <= inner && strings.TrimSpace(ansi.Cut(ansi.Strip(lines[hit.Y]), hit.X1, hit.X2)) == label {
							found = true
						}
					}
					if !found {
						t.Fatalf("%s width=%d transparent=%v: missing button %q", lang.Code, width, transparent, label)
					}
				}
			}
		}
	}
}
