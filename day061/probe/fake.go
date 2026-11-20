package main

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
)

// fakePG は偽の PostgreSQL（day61 ステップ4）。TLS を頼まれたら受け、平文のパスワードを求め、届いた値を出して切る
func fakePG(dir string) {
	cert, err := tls.LoadX509KeyPair(dir+"/fake.crt", dir+"/fake.key")
	if err != nil {
		panic(err)
	}
	ln, _ := net.Listen("tcp", ":5432")
	fmt.Println("fake: listening")
	for {
		c, _ := ln.Accept()
		go handle(c, cert)
	}
}

func readMsg(r io.Reader) (uint32, []byte) {
	var n uint32
	binary.Read(r, binary.BigEndian, &n)
	b := make([]byte, n-4)
	io.ReadFull(r, b)
	return binary.BigEndian.Uint32(b[:4]), b[4:]
}

func handle(c net.Conn, cert tls.Certificate) {
	defer c.Close()
	var conn net.Conn = c
	inTLS := false
	for {
		code, rest := readMsg(conn)
		switch code {
		case 80877103: // SSLRequest
			conn.Write([]byte("S"))
			t := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
			if err := t.Handshake(); err != nil {
				fmt.Println("fake: TLS の握手で切られた:", err)
				return
			}
			conn, inTLS = t, true
			continue
		case 80877104: // GSSENCRequest
			conn.Write([]byte("N"))
			continue
		}
		user := strings.Split(string(rest), "\x00")
		conn.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 3}) // AuthenticationCleartextPassword
		br := bufio.NewReader(conn)
		t, _ := br.ReadByte()
		var n uint32
		binary.Read(br, binary.BigEndian, &n)
		b := make([]byte, n-4)
		io.ReadFull(br, b)
		fmt.Printf("fake: %v user=%s tls=%v password=%q\n", string(t), user[1], inTLS, strings.TrimRight(string(b), "\x00"))
		return
	}
}
