package speech

import (
	"runtime"
	"testing"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// The sentence goes into memory, so the test makes no sound.
func TestSpeaksIntoMemory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	v, done, err := open()
	if err != nil {
		t.Skip("this Windows has no voices: ", err)
	}
	defer done()
	name, english := choose(v)
	if name == "" {
		t.Skip("this Windows has no voices")
	}
	t.Logf("%s, English: %v", name, english)
	unknown, err := oleutil.CreateObject("SAPI.SpMemoryStream")
	if err != nil {
		t.Fatal(err)
	}
	defer unknown.Release()
	stream, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Release()
	if _, err := oleutil.PutPropertyRef(v, "AudioOutputStream", stream); err != nil {
		t.Fatal(err)
	}
	length := func(text string) int64 {
		t.Helper()
		if _, err := oleutil.CallMethod(v, "Speak", text, notXML); err != nil {
			t.Fatal(err)
		}
		position, err := oleutil.CallMethod(stream, "Seek", 0, 1) // from where it stands
		if err != nil {
			t.Fatal(err)
		}
		return position.Val
	}
	short := length("Turn left.")
	long := length("In 300 metres, turn left, then turn right <and> follow the road.") - short
	if short < 1000 || long <= short {
		t.Fatalf("%d and %d bytes of sound", short, long)
	}
}
