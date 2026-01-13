package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"time"
)

const (
	maxFrameLen = 32 << 20 // 32MiB
)

func readFrame(r io.Reader) ([]byte, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(lenBuf[:])
	if n > maxFrameLen {
		return nil, fmt.Errorf("frame too large: %d", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	return b, nil
}

func writeFrame(w io.Writer, p []byte) error {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(p)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err := w.Write(p)
	return err
}

func main() {
	var (
		target   = flag.String("addr", "127.0.0.1:9999", "server addr")
		size     = flag.Int("size", 256*1024, "payload bytes per request")
		count    = flag.Int("count", 20, "number of requests")
		interval = flag.Duration("interval", 300*time.Millisecond, "sleep between requests")
		timeout  = flag.Duration("timeout", 5*time.Second, "dial timeout")
	)
	flag.Parse()

	d := &net.Dialer{Timeout: *timeout}
	// Dial 側も明示的に MPTCP を ON にする（TCP Dial のままだと MPTCP にならない環境がある）
	d.SetMultipathTCP(true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c, err := d.DialContext(ctx, "tcp", *target)
	if err != nil {
		log.Fatalf("dial failed: %v", err)
	}
	defer c.Close()

	_ = c.SetDeadline(time.Now().Add(10 * time.Minute))
	log.Printf("connected: local=%s remote=%s", c.LocalAddr(), c.RemoteAddr())

	buf := make([]byte, *size)
	for i := 0; i < *count; i++ {
		if _, err := rand.Read(buf); err != nil {
			log.Fatalf("rand: %v", err)
		}

		t0 := time.Now()
		if err := writeFrame(c, buf); err != nil {
			log.Fatalf("write: %v", err)
		}
		resp, err := readFrame(c)
		if err != nil {
			log.Fatalf("read: %v", err)
		}
		rtt := time.Since(t0)

		if len(resp) != len(buf) {
			log.Fatalf("size mismatch: sent=%d recv=%d", len(buf), len(resp))
		}

		// 内容一致チェック（重いので先頭だけ）
		if len(resp) > 0 && resp[0] != buf[0] {
			log.Fatalf("content mismatch at first byte")
		}

		fmt.Printf("ok #%d size=%d rtt=%s\n", i+1, len(buf), rtt)

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			break
		}
		time.Sleep(*interval)
	}
}
