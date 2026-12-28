// Package tray shows the agent in the notification area.
package tray

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sync"

	"fyne.io/systray"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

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

func summary(s diagnostics.Status) (string, color.NRGBA) {
	green, amber, red := color.NRGBA{34, 150, 94, 255}, color.NRGBA{214, 140, 20, 255}, color.NRGBA{200, 50, 50, 255}
	switch {
	case s.Connection == diagnostics.Unauthorized:
		return "Access revoked - pair this PC again", red
	case s.Connection == diagnostics.Offline:
		return fmt.Sprintf("Server not reachable - %d samples waiting", s.QueuedSamples), amber
	case s.Connection == diagnostics.Connecting:
		return "Connecting...", amber
	case s.Demo:
		return "Demo: sending simulated data", green
	case s.GameState == protocol.GameReceiving:
		return "Online - receiving telemetry", green
	case s.GameState == protocol.GameInvalidData:
		return "Online - select the Motor Town v1 format in the game", amber
	default:
		return "Online - waiting for the game", amber
	}
}

// Run shows the icon and runs the agent until the user quits or the context ends.
func Run(ctx context.Context, server string, o runner.Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var result error
	var wg sync.WaitGroup
	systray.Run(func() {
		systray.SetIcon(icon(color.NRGBA{214, 140, 20, 255}))
		systray.SetTooltip("Motor Town Fleet Agent")
		state := systray.AddMenuItem("Starting...", "")
		state.Disable()
		systray.AddSeparator()
		open := systray.AddMenuItem("Open dashboard", "")
		on, _ := Autostart()
		auto := systray.AddMenuItemCheckbox("Start at login", "", on)
		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit", "")
		if config.CheckServerURL(server) != nil {
			open.Disable()
		}
		last := ""
		o.OnStatus = func(s diagnostics.Status) {
			text, c := summary(s)
			if text != last {
				last = text
				state.SetTitle(text)
				systray.SetTooltip("Motor Town Fleet Agent\n" + text)
				systray.SetIcon(icon(c))
			}
		}
		wg.Go(func() {
			result = runner.Run(ctx, o)
			systray.Quit()
		})
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					_ = openBrowser(server)
				case <-auto.ClickedCh:
					if err := SetAutostart(!auto.Checked()); err != nil {
						ShowError(err.Error())
					} else if auto.Checked() {
						auto.Uncheck()
					} else {
						auto.Check()
					}
				case <-quit.ClickedCh:
					cancel() // the runner stores its queue, then the icon disappears
					return
				case <-ctx.Done():
					return
				}
			}
		}()
	}, nil)
	cancel()
	wg.Wait()
	return result
}
