package desk

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"writer/desk/kit"
	"writer/locales"
)

var cmdFocus = &command{
	label:   locales.CmdFocus,
	key:     ui.KeyF11,
	onMac:   true,
	macKey:  ui.KeyF,
	macMods: ui.Ctrl | ui.Super,
	page:    pageAny,
	by:      byDesk,
	can:     func(a *App) bool { return a.Store != nil && a.page == pageWrite },
	when:    func(a *App) bool { return a.Store != nil && a.page == pageWrite },
	run:     func(a *App) { a.write.focus = !a.write.focus },
}

func (a *App) focusTool(c *ui.Context) {
	key := "F11"
	if runtime.GOOS == "darwin" {
		key = "⌃⌘F"
	}
	if a.write.focus {
		if kit.IconButton(c, kit.IcShrink, locales.TabExitFocus(), a.pal.Ink).Tooltip(locales.TabExitFocusTip(key)).KeepFocus().Clicked() {
			a.write.focus = false
		}
		return
	}
	if kit.IconButton(c, kit.IcExpand, locales.CmdFocus(), ui.Color{}).Tooltip(locales.TabFocusTip(key)).KeepFocus().Clicked() {
		a.write.focus = true
	}
}
