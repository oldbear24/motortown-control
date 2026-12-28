// Package udp receives telemetry datagrams without ever blocking on the consumer.
package udp

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/decoder"
)

// Datagram is one received packet.
type Datagram struct {
	Data []byte
	At   time.Time
}

// Listener reads one UDP socket.
type Listener struct {
	conn    *net.UDPConn
	out     chan Datagram
	Packets atomic.Int64
	Bytes   atomic.Int64
	Dropped atomic.Int64 // the consumer was too slow
}

// Listen opens the socket.
func Listen(address string) (*Listener, error) {
	addr, err := net.ResolveUDPAddr("udp4", address)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(1 << 20) // best effort
	return &Listener{conn: conn, out: make(chan Datagram, 256)}, nil
}

// Address returns the bound address.
func (l *Listener) Address() string { return l.conn.LocalAddr().String() }

// C delivers the packets. It is closed when Run returns.
func (l *Listener) C() <-chan Datagram { return l.out }

// Run receives until the context ends. When the bounded channel is full, new packets are
// dropped and counted, so memory use does not depend on the sender.
func (l *Listener) Run(ctx context.Context) error {
	defer close(l.out)
	stop := context.AfterFunc(ctx, func() { l.conn.Close() })
	defer stop()
	defer l.conn.Close()
	buf := make([]byte, decoder.MaxDatagram+1)
	for {
		n, _, err := l.conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && !errors.Is(err, net.ErrClosed) {
				// Windows reports oversized datagrams (WSAEMSGSIZE) as errors. They are
				// invalid, not fatal.
				l.Packets.Add(1)
				l.deliver(Datagram{Data: make([]byte, decoder.MaxDatagram+1), At: time.Now()})
				continue
			}
			return err
		}
		l.Packets.Add(1)
		l.Bytes.Add(int64(n))
		l.deliver(Datagram{Data: append([]byte(nil), buf[:n]...), At: time.Now()})
	}
}

func (l *Listener) deliver(d Datagram) {
	select {
	case l.out <- d:
	default:
		l.Dropped.Add(1)
	}
}
