package instancealert

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"strings"
)

func interactiveDesktop() bool {
	ok, _ := svc.IsAnInteractiveSession()
	return ok
}

func dialog(title, message string, warning bool) error {
	text, _ := windows.UTF16PtrFromString(strings.ReplaceAll(message, "\x00", "�"))
	caption, _ := windows.UTF16PtrFromString(title)
	icon := uint32(windows.MB_ICONERROR)
	if warning {
		icon = windows.MB_ICONWARNING
	}
	_, e := windows.MessageBox(0, text, caption, windows.MB_OK|icon|windows.MB_SETFOREGROUND)
	return e
}
