package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"time"
)

const (
	addr        = ":9999"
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

func handleConn(c net.Conn) {
	defer c.Close()

	_ = c.SetDeadline(time.Now().Add(10 * time.Minute))
	log.Printf("accepted: local=%s remote=%s", c.LocalAddr(), c.RemoteAddr())

	for {
		msg, err := readFrame(c)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			log.Printf("read error: %v", err)
			return
		}

		// ここで msg は「謎のバイナリ」。そのまま返す。
		if err := writeFrame(c, msg); err != nil {
			log.Printf("write error: %v", err)
			return
		}
	}
}

func main() {
	// Go 1.24 は「Listen がデフォルトで MPTCP になり得る」ので、
	// 検証用途として明示的に ON にする（環境差分でブレないようにする）
	lc := &net.ListenConfig{}
	lc.SetMultipathTCP(true)

	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		log.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	host, _ := os.Hostname()
	log.Printf("host=%s listening on %s", host, addr)

	for {
		c, err := ln.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}
		go handleConn(c)
	}
}
