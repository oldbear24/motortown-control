package speech

import (
	"runtime"
	"sync"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	notXML    = 16 // names of places must never be read as commands for the voice
	comMaybe  = 1  // S_FALSE: the thread was prepared before
	firstWait = 5 * time.Second
)

var (
	queue = make(chan sentence, waiting)
	once  sync.Once
	ready = make(chan struct{})
	voice Voice
)

// begin starts the thread that owns the voice. It speaks one sentence after the other.
func begin() {
	once.Do(func() {
		go func() {
			runtime.LockOSThread()
			v, done, err := open()
			if err == nil {
				defer done()
				voice.Available = true
				voice.Name, voice.English = choose(v)
			}
			close(ready)
			for s := range queue {
				if err == nil && time.Since(s.at) < tooLate {
					_, _ = oleutil.CallMethod(v, "Speak", s.text, notXML)
				}
			}
		}()
	})
}

func open() (v *ole.IDispatch, done func(), err error) {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if e, ok := err.(*ole.OleError); !ok || e.Code() != comMaybe {
			return nil, nil, err
		}
	}
	unknown, err := oleutil.CreateObject("SAPI.SpVoice")
	if err != nil {
		ole.CoUninitialize()
		return nil, nil, err
	}
	defer unknown.Release()
	if v, err = unknown.QueryInterface(ole.IID_IDispatch); err != nil {
		ole.CoUninitialize()
		return nil, nil, err
	}
	return v, func() { v.Release(); ole.CoUninitialize() }, nil
}

// choose takes an English voice if there is one, and returns the name of the voice.
func choose(v *ole.IDispatch) (name string, english bool) {
	for _, wanted := range []string{"Language=" + language, "Language=809"} { // United States, United Kingdom
		list, err := oleutil.CallMethod(v, "GetVoices", wanted, "")
		if err != nil {
			continue
		}
		voices := list.ToIDispatch()
		if n, err := oleutil.GetProperty(voices, "Count"); err == nil && n.Val > 0 {
			if first, err := oleutil.CallMethod(voices, "Item", 0); err == nil {
				_, err = oleutil.PutPropertyRef(v, "Voice", first.ToIDispatch())
				english = err == nil
				_ = first.Clear()
			}
		}
		_ = list.Clear()
		if english {
			break
		}
	}
	if current, err := oleutil.GetProperty(v, "Voice"); err == nil {
		if text, err := oleutil.CallMethod(current.ToIDispatch(), "GetDescription"); err == nil {
			name = text.ToString()
			_ = text.Clear()
		}
		_ = current.Clear()
	}
	return name, english
}

// Say queues a sentence. It never blocks: when too much is waiting, the sentence is lost.
func Say(text string) {
	begin()
	select {
	case queue <- sentence{text, time.Now()}:
	default:
	}
}

// Info returns the voice that is used.
func Info() Voice {
	begin()
	select {
	case <-ready:
		return voice
	case <-time.After(firstWait):
		return Voice{}
	}
}
