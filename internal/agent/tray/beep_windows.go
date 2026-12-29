package tray

import "golang.org/x/sys/windows"

var messageBeep = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBeep")

// Beep plays the warning sound of Windows. It is heard while the game fills the screen.
func Beep() { _, _, _ = messageBeep.Call(0x30) }
