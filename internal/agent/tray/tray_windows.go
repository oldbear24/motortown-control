// Package tray shows the app in the notification area and manages the start at login.
package tray

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"

	"fyne.io/systray"

	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Available tells whether this system has a notification area and a start at login.
const Available = true

// icon draws a disc in the state's colour. The tooltip carries the same information as
// text, so the colour is never the only signal.
func icon(c color.NRGBA) []byte {
	const n = 32
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			switch d := dx*dx + dy*dy; {
			case d <= 7*7:
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			case d <= 15*15:
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var p bytes.Buffer
	_ = png.Encode(&p, img)
	var ico bytes.Buffer // one PNG image in an ICO container
	_ = binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, 1})
	ico.Write([]byte{n, n, 0, 0})
	_ = binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
	_ = binary.Write(&ico, binary.LittleEndian, []uint32{uint32(p.Len()), 22})
	ico.Write(p.Bytes())
	return ico.Bytes()
}

var green, amber, red = color.NRGBA{34, 150, 94, 255}, color.NRGBA{214, 140, 20, 255}, color.NRGBA{200, 50, 50, 255}

func summary(s diagnostics.Status) (string, color.NRGBA) {
	recording := s.GameState == protocol.GameReceiving
	switch {
	case s.GameState == protocol.GameInvalidData:
		return "Select the Motor Town v1 format in the game", red
	case s.Connection == diagnostics.Unauthorized:
		return "Access was revoked. Recording on this PC only", red
	case s.Connection == diagnostics.Outdated:
		return "The server has to be updated. Drives are kept on this PC", amber
	case s.Connection == diagnostics.Offline:
		return fmt.Sprintf("Server not reachable. %d samples are waiting", s.QueuedSamples), amber
	case s.Demo && recording:
		return "Demo: simulated drive", green
	case recording && s.Connection == diagnostics.Local:
		return "Recording on this PC", green
	case recording:
		return "Recording and sending to " + s.Company, green
	default:
		return "Waiting for the game", amber
	}
}

// Tray is the icon in the notification area.
type Tray struct {
	mu    sync.Mutex
	state *systray.MenuItem
	last  string
}

// Start shows the icon. It runs on a thread of its own, next to the window's.
func Start(open, quit func()) *Tray {
	t := &Tray{}
	go func() {
		runtime.LockOSThread()
		systray.Run(func() {
			systray.SetIcon(icon(amber))
			systray.SetTooltip("Motor Town Fleet")
			systray.SetOnTapped(open)
			state := systray.AddMenuItem("Starting", "")
			state.Disable()
			systray.AddSeparator()
			show := systray.AddMenuItem("Open", "")
			end := systray.AddMenuItem("Quit", "")
			t.mu.Lock()
			t.state = state
			t.mu.Unlock()
			go func() {
				for {
					select {
					case <-show.ClickedCh:
						open()
					case <-end.ClickedCh:
						quit()
						return
					}
				}
			}()
		}, nil)
	}()
	return t
}

// Update shows a new state.
func (t *Tray) Update(s diagnostics.Status) {
	t.mu.Lock()
	defer t.mu.Unlock()
	text, c := summary(s)
	if t.state == nil || text == t.last {
		return
	}
	t.last = text
	t.state.SetTitle(text)
	systray.SetTooltip("Motor Town Fleet\n" + text)
	systray.SetIcon(icon(c))
}

// Stop removes the icon.
func (t *Tray) Stop() { systray.Quit() }
