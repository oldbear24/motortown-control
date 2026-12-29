// Command telemetry-fixture sends SYNTHETIC native packets to a UDP port. It tests the
// receive path without the game. Never use it with an agent of a real organization: the
// agent cannot distinguish these packets from the game's.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/providers"
)

func main() {
	target := flag.String("target", "127.0.0.1:33330", "loopback UDP target")
	duration := flag.Duration("duration", 30*time.Second, "how long to send")
	rate := flag.Int("rate", 60, "packets per second")
	vehicle := flag.Int("vehicle", 0, "simulated vehicle, 0 to 2")
	speedup := flag.Float64("speedup", 1, "simulated seconds per real second")
	offset := flag.Float64("offset", 0, "move the simulated world by this many metres in X and Y")
	id := flag.Int64("id", 0, "use this vehicle ID; the game gives negative ones to vehicles of players")
	replay := flag.String("replay", "", "send a file made by \"agent capture\" instead")
	flag.Parse()
	addr, err := netip.ParseAddrPort(*target)
	if err != nil || !addr.Addr().IsLoopback() {
		log.Fatal("only loopback targets are allowed")
	}
	conn, err := net.Dial("udp4", *target)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	sent := 0
	if *replay != "" {
		f, err := os.Open(*replay)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		start := time.Now()
		for lines := bufio.NewScanner(f); lines.Scan(); sent++ {
			var row struct {
				TMs int64
				Hex string
			}
			if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
				log.Fatal(err)
			}
			data, err := hex.DecodeString(row.Hex)
			if err != nil {
				log.Fatal(err)
			}
			time.Sleep(time.Until(start.Add(time.Duration(row.TMs) * time.Millisecond)))
			_, _ = conn.Write(data)
		}
		fmt.Println("packets sent:", sent)
		return
	}
	if *rate < 1 || *rate > 100_000 {
		log.Fatal("rate out of range")
	}
	sim, err := providers.NewSimulator(*vehicle)
	if err != nil {
		log.Fatal(err)
	}
	start := time.Now()
	for time.Since(start) < *duration {
		// Send in proportion to the elapsed time: Windows timers are too coarse for more.
		for want := int(time.Since(start).Seconds() * float64(*rate)); sent < want; sent++ {
			data := sim.Step(*speedup / float64(*rate))
			for _, at := range []int{32, 36} { // X and Y of the position, in centimetres
				v := math.Float32frombits(binary.LittleEndian.Uint32(data[at:])) + float32(*offset*100)
				binary.LittleEndian.PutUint32(data[at:], math.Float32bits(v))
			}
			if *id != 0 {
				binary.LittleEndian.PutUint64(data[20:], uint64(*id))
			}
			_, _ = conn.Write(data) // nobody listening is fine
		}
		time.Sleep(time.Millisecond)
	}
	fmt.Println("packets sent:", sent)
}
