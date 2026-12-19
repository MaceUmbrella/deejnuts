package deej

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func wsTestConn(raw []byte) (*wsConn, func()) {
	a, b := net.Pipe()
	go io.Copy(io.Discard, b) // takes what the client writes (pong, close)
	return &wsConn{conn: a, br: bufio.NewReader(bytes.NewReader(raw))}, func() { a.Close(); b.Close() }
}

func TestWSRejectsBadControlFrames(t *testing.T) {
	big := append([]byte{0x89, 126, 0, 126}, make([]byte, 126)...) // ping with 126 bytes
	cases := map[string][]byte{
		"ping over 125 bytes": big,
		"ping not final":      {0x09, 0x00},
		"close not final":     {0x08, 0x00},
	}
	for name, raw := range cases {
		ws, done := wsTestConn(append(raw, 0x81, 0x01, 'x'))
		if msg, err := ws.readMessage(); err == nil {
			t.Errorf("%s: accepted (%q)", name, msg)
		}
		done()
	}
	// a normal ping is answered and the next text message is read
	ws, done := wsTestConn([]byte{0x89, 0x02, 'h', 'i', 0x81, 0x01, 'x'})
	defer done()
	if msg, err := ws.readMessage(); err != nil || string(msg) != "x" {
		t.Errorf("normal ping: %q %v", msg, err)
	}
}

// obsKeepAliveServer completes the OBS handshake (no password). When answer is false it never
// reads again, so it never answers a ping
func obsKeepAliveServer(t *testing.T, answer bool, conns, pings *int32) (host string, port int, stop func()) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, rw, _ := w.(http.Hijacker).Hijack()
		defer c.Close()
		atomic.AddInt32(conns, 1)
		c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			wsAccept(r.Header.Get("Sec-WebSocket-Key")) + "\r\nSec-WebSocket-Protocol: obswebsocket.json\r\n\r\n"))
		ws := &wsConn{conn: c, br: rw.Reader}
		serverFrame(c, []byte(`{"op":0,"d":{"obsWebSocketVersion":"5.0.0","rpcVersion":1}}`))
		if _, err := ws.readMessage(); err != nil {
			return
		}
		serverFrame(c, []byte(`{"op":2,"d":{"negotiatedRpcVersion":1}}`))
		if !answer {
			io.Copy(io.Discard, c) // read the bytes, ignore the pings
			return
		}
		for {
			// the client only sends empty pings from now on: header (2) + mask (4)
			f := make([]byte, 6)
			if _, err := io.ReadFull(rw.Reader, f); err != nil {
				return
			}
			if f[0]&0x0f == 0x9 {
				atomic.AddInt32(pings, 1)
				c.Write([]byte{0x8A, 0x00}) // pong
			}
		}
	}))
	h, p, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	n, _ := strconv.Atoi(p)
	return h, n, srv.Close
}

func TestOBSPingKeepsConnectionAlive(t *testing.T) {
	oldP, oldD := obsPingEvery, obsDeadAfter
	obsPingEvery, obsDeadAfter = 50*time.Millisecond, 400*time.Millisecond
	defer func() { obsPingEvery, obsDeadAfter = oldP, oldD }()
	var conns, pings int32
	host, port, stop := obsKeepAliveServer(t, true, &conns, &pings)
	defer stop()
	c := newOBSClient(OBSConfig{Enabled: true, Host: host, Port: port}, nil)
	defer c.Close()
	time.Sleep(1500 * time.Millisecond) // more than 3 times the dead time
	if ok, _ := c.Status(); !ok {
		t.Error("the client lost a connection that answers pings")
	}
	if n := atomic.LoadInt32(&conns); n != 1 {
		t.Errorf("connections = %d, want 1", n)
	}
	if atomic.LoadInt32(&pings) < 3 {
		t.Errorf("pings seen = %d", atomic.LoadInt32(&pings))
	}
}

func TestOBSSilentServerIsDeadAndReconnects(t *testing.T) {
	oldP, oldD := obsPingEvery, obsDeadAfter
	obsPingEvery, obsDeadAfter = 50*time.Millisecond, 300*time.Millisecond
	defer func() { obsPingEvery, obsDeadAfter = oldP, oldD }()
	var conns, pings int32
	host, port, stop := obsKeepAliveServer(t, false, &conns, &pings)
	defer stop()
	c := newOBSClient(OBSConfig{Enabled: true, Host: host, Port: port}, nil)
	defer c.Close()
	// the first connection must be dropped after the dead time, then the backoff (2 s) and a new one
	deadline := time.Now().Add(6 * time.Second)
	for atomic.LoadInt32(&conns) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("no reconnect (connections = %d)", atomic.LoadInt32(&conns))
		}
		time.Sleep(20 * time.Millisecond)
	}
}
