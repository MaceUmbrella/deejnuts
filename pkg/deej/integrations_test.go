package deej

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
	"time"
)

func TestMQTTEncoding(t *testing.T) {
	// remaining length examples from the MQTT 3.1.1 spec
	for n, want := range map[int][]byte{0: {0}, 127: {0x7f}, 128: {0x80, 0x01}, 16383: {0xff, 0x7f}, 16384: {0x80, 0x80, 0x01}} {
		if got := mqttRemaining(n); !bytes.Equal(got, want) {
			t.Errorf("remaining(%d) = %x, want %x", n, got, want)
		}
	}
	pub, _ := encodeMQTTPublish("a/b", []byte("42"), true)
	want := []byte{0x31, 0x07, 0x00, 0x03, 'a', '/', 'b', '4', '2'}
	if !bytes.Equal(pub, want) {
		t.Errorf("publish = %x, want %x", pub, want)
	}
	if pub, _ := encodeMQTTPublish("a", []byte("1"), false); pub[0] != 0x30 {
		t.Errorf("publish without retain: first byte %x", pub[0])
	}
	conn := encodeMQTTConnect("id", "u", "p")
	want = []byte{0x10, 0x15, 0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, 0xC2, 0x00, 0x3C, 0x00, 0x02, 'i', 'd', 0x00, 0x01, 'u', 0x00, 0x01, 'p'}
	want[1] = byte(len(want) - 2)
	if !bytes.Equal(conn, want) {
		t.Errorf("connect = %x, want %x", conn, want)
	}
	if c := encodeMQTTConnect("id", "", ""); c[9] != 0x02 {
		t.Errorf("connect flags without user = %x", c[9])
	}
}

func TestOSCEncoding(t *testing.T) {
	got := encodeOSC("/deej/slider/0", 0.5)
	// "/deej/slider/0" is 14 bytes + NUL padding to 16, ",f" + 2 NUL, then float 0.5 big endian
	want := append([]byte("/deej/slider/0\x00\x00"), []byte(",f\x00\x00")...)
	want = append(want, 0x3f, 0x00, 0x00, 0x00)
	if !bytes.Equal(got, want) {
		t.Errorf("osc = %q, want %q", got, want)
	}
	if len(encodeOSC("/a", 1))%4 != 0 {
		t.Error("osc message length is not a multiple of 4")
	}
}

func TestOBSAuthVector(t *testing.T) {
	// example values from the obs-websocket 5 protocol documentation
	got := obsAuth("supersecretpassword", "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI=", "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=")
	if want := "1Ct943GAT+6YQUUX47Ia/ncufilbe6+oD6lY+5kaCu4="; got != want {
		t.Errorf("auth = %s, want %s", got, want)
	}
}

func TestThrottleTrailingSend(t *testing.T) {
	var mu sync.Mutex
	var sent []float32
	var times []time.Time
	th := newThrottled(60*time.Millisecond, 0, func(v float32) error {
		mu.Lock()
		sent = append(sent, v)
		times = append(times, time.Now())
		mu.Unlock()
		return nil
	}, nil)
	defer th.close()
	for i := 0; i <= 50; i++ { // a fast burst: 51 values in a few ms
		th.submit(float32(i) / 100)
	}
	time.Sleep(250 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(sent) < 1 || len(sent) > 3 {
		t.Fatalf("sent %d values for a burst, want 1 to 3: %v", len(sent), sent)
	}
	if last := sent[len(sent)-1]; last != 0.5 {
		t.Errorf("last value sent = %v, want 0.5 (trailing send)", last)
	}
	for i := 1; i < len(times); i++ {
		if d := times[i].Sub(times[i-1]); d < 50*time.Millisecond {
			t.Errorf("sends %d and %d are only %v apart", i-1, i, d)
		}
	}
}

func TestThrottleDoesNotBlockAndReportsErrorOnce(t *testing.T) {
	block := make(chan struct{})
	var statuses []string
	var mu sync.Mutex
	th := newThrottled(time.Millisecond, 0, func(v float32) error {
		<-block
		return nil
	}, func(err error) { mu.Lock(); statuses = append(statuses, "x"); mu.Unlock() })
	start := time.Now()
	for i := 0; i < 1000; i++ {
		th.submit(float32(i))
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Error("submit blocked")
	}
	close(block)
	th.close()

	// same error again and again: one report
	n := 0
	th2 := newThrottled(time.Millisecond, 0, func(v float32) error { return http.ErrAbortHandler }, func(err error) { mu.Lock(); n++; mu.Unlock() })
	for i := 0; i < 5; i++ {
		th2.submit(float32(i))
		time.Sleep(10 * time.Millisecond)
	}
	th2.close()
	mu.Lock()
	defer mu.Unlock()
	if n != 1 {
		t.Errorf("status reported %d times for one repeated error, want 1", n)
	}
}

func TestRenderTemplate(t *testing.T) {
	if got := renderTemplate(`{"v":{value},"f":{value01}}`, 0.5); got != `{"v":50,"f":0.500}` {
		t.Errorf("render = %s", got)
	}
	if got := renderTemplate("http://x/{value}", 1.7); got != "http://x/100" {
		t.Errorf("render clamp = %s", got)
	}
}

func TestHTTPOutput(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotBody, gotMethod, gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 100)
		n, _ := r.Body.Read(b)
		mu.Lock()
		gotPath, gotBody, gotMethod, gotCT = r.URL.RequestURI(), string(b[:n]), r.Method, r.Header.Get("Content-Type")
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/bad") {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()

	if err := newHTTPOutput(OutputConfig{URL: srv.URL + "/set?v={value}&f={value01}", Method: "GET"}).send(0.25); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if gotPath != "/set?v=25&f=0.250" || gotMethod != "GET" {
		t.Errorf("GET: %s %s", gotMethod, gotPath)
	}
	mu.Unlock()
	if err := newHTTPOutput(OutputConfig{URL: srv.URL + "/x", Method: "POST", Body: `{"level":{value}}`}).send(1); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if gotBody != `{"level":100}` || gotMethod != "POST" || gotCT != "application/json" {
		t.Errorf("POST: %s %q %s", gotMethod, gotBody, gotCT)
	}
	mu.Unlock()
	if err := newHTTPOutput(OutputConfig{URL: srv.URL + "/bad", Method: "GET"}).send(0); err == nil {
		t.Error("a 500 answer is not an error")
	}
}

func TestOSCOutputUDP(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no UDP")
	}
	defer pc.Close()
	o := &oscOutput{cfg: OutputConfig{Host: pc.LocalAddr().String(), Address: "/deej/slider/1"}}
	defer o.close()
	if err := o.send(0.75); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf[:n], encodeOSC("/deej/slider/1", 0.75)) {
		t.Errorf("got %q", buf[:n])
	}
	if bits := binary.BigEndian.Uint32(buf[n-4 : n]); math.Float32frombits(bits) != 0.75 {
		t.Error("float argument is wrong")
	}
}

func TestMQTTOutputFakeBroker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no TCP")
	}
	defer ln.Close()
	type pkt struct {
		first byte
		body  []byte
	}
	pkts := make(chan pkt, 10)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		for {
			first, body, err := readMQTTPacket(br)
			if err != nil {
				return
			}
			pkts <- pkt{first, body}
			if first>>4 == 1 {
				c.Write([]byte{0x20, 0x02, 0x00, 0x00})
			}
		}
	}()

	m := newMQTTOutput(OutputConfig{Broker: ln.Addr().String(), Topic: "deej/s0", Retain: true, Username: "u", Password: "p"})
	if err := m.send(0.5); err != nil {
		t.Fatal(err)
	}
	get := func() pkt {
		select {
		case p := <-pkts:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("no packet")
		}
		return pkt{}
	}
	if p := get(); p.first != 0x10 || !bytes.Contains(p.body, []byte("MQTT")) {
		t.Errorf("first packet is not CONNECT: %x", p.first)
	}
	p := get()
	if p.first != 0x31 || !bytes.HasSuffix(p.body, []byte("50")) || !bytes.Contains(p.body, []byte("deej/s0")) {
		t.Errorf("publish = %x %q", p.first, p.body)
	}
	m.close()
	if p := get(); p.first != 0xE0 {
		t.Errorf("last packet = %x, want DISCONNECT", p.first)
	}
}

func TestMQTTBackoffWhenBrokerMissing(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	m := newMQTTOutput(OutputConfig{Broker: addr, Topic: "t"})
	if err := m.send(1); err == nil {
		t.Fatal("expected an error")
	}
	start := time.Now()
	if err := m.send(1); err == nil || time.Since(start) > 100*time.Millisecond {
		t.Error("a second send inside the wait should fail fast")
	}
}

// ---------- fake obs-websocket server ----------

func serverFrame(w net.Conn, payload []byte) {
	hdr := []byte{0x81}
	switch n := len(payload); {
	case n < 126:
		hdr = append(hdr, byte(n))
	default:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	}
	w.Write(append(hdr, payload...))
}

func TestOBSClientAgainstFakeServer(t *testing.T) {
	const password, salt, challenge = "pw", "SALT", "CHALLENGE"
	var mu sync.Mutex
	var volumes []map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-WebSocket-Protocol") != "obswebsocket.json" {
			t.Error("subprotocol missing")
		}
		hj := w.(http.Hijacker)
		c, rw, _ := hj.Hijack()
		defer c.Close()
		c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			wsAccept(r.Header.Get("Sec-WebSocket-Key")) + "\r\nSec-WebSocket-Protocol: obswebsocket.json\r\n\r\n"))
		ws := &wsConn{conn: c, br: rw.Reader}
		serverFrame(c, []byte(`{"op":0,"d":{"obsWebSocketVersion":"5.0.0","rpcVersion":1,"authentication":{"challenge":"`+challenge+`","salt":"`+salt+`"}}}`))
		raw, err := ws.readMessage()
		if err != nil {
			return
		}
		var m struct {
			Op int `json:"op"`
			D  struct {
				RPC  int    `json:"rpcVersion"`
				Auth string `json:"authentication"`
			} `json:"d"`
		}
		json.Unmarshal(raw, &m)
		if m.Op != 1 || m.D.RPC != 1 || m.D.Auth != obsAuth(password, salt, challenge) {
			return // wrong password: close
		}
		serverFrame(c, []byte(`{"op":2,"d":{"negotiatedRpcVersion":1}}`))
		for {
			raw, err := ws.readMessage()
			if err != nil {
				return
			}
			var req struct {
				D struct {
					Type string                 `json:"requestType"`
					ID   string                 `json:"requestId"`
					Data map[string]interface{} `json:"requestData"`
				} `json:"d"`
			}
			json.Unmarshal(raw, &req)
			switch req.D.Type {
			case "GetInputList":
				serverFrame(c, []byte(`{"op":7,"d":{"requestType":"GetInputList","requestId":"`+req.D.ID+`","requestStatus":{"result":true,"code":100},"responseData":{"inputs":[{"inputName":"Mic/Aux"},{"inputName":"Game Audio"}]}}}`))
			case "SetInputVolume":
				mu.Lock()
				volumes = append(volumes, req.D.Data)
				mu.Unlock()
			}
		}
	}))
	defer srv.Close()

	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p := 0
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	c := newOBSClient(OBSConfig{Enabled: true, Host: host, Port: p, Password: password}, nil)
	defer c.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if ok, _ := c.Status(); ok {
			break
		}
		if time.Now().After(deadline) {
			ok, text := c.Status()
			t.Fatalf("not connected: %v %s", ok, text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	names, err := c.Inputs()
	if err != nil || len(names) != 2 || names[1] != "Game Audio" {
		t.Fatalf("inputs = %v, %v", names, err)
	}
	c.SetInputVolume("Game Audio", 0.3)
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(volumes) != 1 || volumes[0]["inputName"] != "Game Audio" || math.Abs(volumes[0]["inputVolumeMul"].(float64)-0.3) > 1e-6 {
		t.Errorf("volumes = %v", volumes)
	}
}

func TestParseExtTarget(t *testing.T) {
	cases := []struct {
		in   string
		want extTarget
		ok   bool
	}{
		{"obs:Game Audio", extTarget{Kind: extOBS, Name: "Game Audio"}, true},
		{"OBS: Mic/Aux ", extTarget{Kind: extOBS, Name: "Mic/Aux"}, true},
		{"obs:", extTarget{}, false},
		{"vm:strip0", extTarget{Kind: extVM, Name: "Strip", Idx: 0}, true},
		{"VM:Bus7", extTarget{Kind: extVM, Name: "Bus", Idx: 7}, true},
		{"vm:strip8", extTarget{}, false},
		{"vm:strip", extTarget{}, false},
		{"vm:strip01", extTarget{}, false},
		{"vm:foo1", extTarget{}, false},
		{"spotify.exe", extTarget{}, false},
		{"deej.current", extTarget{}, false},
	}
	for _, c := range cases {
		got, ok := parseExtTarget(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parseExtTarget(%q) = %v %v, want %v %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if p := (extTarget{Kind: extVM, Name: "Bus", Idx: 3}).vmParam(); p != "Bus[3].Gain" {
		t.Errorf("param = %s", p)
	}
}

func TestVMGain(t *testing.T) {
	for v, want := range map[float32]float32{0: -60, 0.75: 0, 1: 12, 0.375: -30, 0.875: 6, -1: -60, 2: 12} {
		if got := vmGainDB(v); math.Abs(float64(got-want)) > 1e-4 {
			t.Errorf("vmGainDB(%v) = %v, want %v", v, got, want)
		}
	}
}

func TestVoicemeeterDirFromUninstall(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\Program Files (x86)\VB\Voicemeeter\VoicemeeterSetup.exe" /x`: "C:/Program Files (x86)/VB/Voicemeeter",
		`C:\VB\Voicemeeter\setup.exe /uninstall`:                          "C:/VB/Voicemeeter",
		``:                                                                "",
	} {
		got := strings.ReplaceAll(voicemeeterDirFromUninstall(in), `\`, "/")
		if got != want {
			t.Errorf("dir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateOutputs(t *testing.T) {
	base := func(o OutputConfig) *EditableConfig {
		return &EditableConfig{Sliders: [][]string{{"master"}, {"mic"}}, Outputs: []OutputConfig{o}}
	}
	good := []OutputConfig{
		{Slider: 0, Type: "http", URL: "http://localhost:8080/v/{value}", Method: "get"},
		{Slider: 1, Type: "http", URL: "https://example.com/x?v={value01}", Method: "POST", Body: "{value}"},
		{Slider: 1, Type: "mqtt", Broker: "localhost:1883", Topic: "deej/s1"},
		{Slider: 0, Type: "osc", Host: "127.0.0.1:9000", Address: "/deej/slider/0"},
	}
	for _, o := range good {
		if err := validateOutputs(base(o)); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
	bad := []OutputConfig{
		{Slider: 2, Type: "osc", Host: "h:1", Address: "/a"},
		{Slider: -1, Type: "osc", Host: "h:1", Address: "/a"},
		{Slider: 0, Type: "http", URL: "ftp://x/y"},
		{Slider: 0, Type: "http", URL: "javascript:alert(1)"},
		{Slider: 0, Type: "http", URL: "http://x", Method: "DELETE"},
		{Slider: 0, Type: "mqtt", Broker: "localhost", Topic: "t"},
		{Slider: 0, Type: "mqtt", Broker: "localhost:0", Topic: "t"},
		{Slider: 0, Type: "mqtt", Broker: "localhost:65536", Topic: "t"},
		{Slider: 0, Type: "mqtt", Broker: "localhost:1883", Topic: " "},
		{Slider: 0, Type: "mqtt", Broker: "localhost:1883", Topic: "a/#"},
		{Slider: 0, Type: "osc", Host: "h:1", Address: "nope"},
		{Slider: 0, Type: "osc", Host: ":9000", Address: "/a"},
		{Slider: 0, Type: "udp"},
	}
	for _, o := range bad {
		if err := validateOutputs(base(o)); err == nil {
			t.Errorf("%+v should not be valid", o)
		}
	}
	ec := base(good[0])
	validateOutputs(ec)
	if ec.Outputs[0].Method != "GET" {
		t.Errorf("method = %q, want GET", ec.Outputs[0].Method)
	}
}

func TestValidateOBS(t *testing.T) {
	ec := &EditableConfig{}
	if err := validateOBS(ec); err != nil || ec.OBS.Host != "127.0.0.1" || ec.OBS.Port != 4455 {
		t.Errorf("defaults: %+v %v", ec.OBS, err)
	}
	for _, p := range []int{-1, 65536} {
		if err := validateOBS(&EditableConfig{OBS: OBSConfig{Host: "h", Port: p}}); err == nil {
			t.Errorf("port %d should not be valid", p)
		}
	}
}

func TestOutputsAndOBSConfigRoundTrip(t *testing.T) {
	ec := defaultEditableConfig()
	ec.Sliders = [][]string{{"master"}, {"obs:Game Audio", "vm:strip0"}}
	ec.Outputs = []OutputConfig{
		{Slider: 0, Type: "mqtt", Broker: "h:1883", Topic: "t", Username: "u", Password: "p", Retain: true},
		{Slider: 1, Type: "http", URL: "http://x/{value}", Method: "POST", Body: `{"v":{value01}}`},
		{Slider: 1, Type: "osc", Host: "h:9", Address: "/a"},
	}
	ec.OBS = OBSConfig{Enabled: true, Host: "10.0.0.2", Port: 4456, Password: "secret"}
	out, err := applyEditableConfig(defaultConfigTemplate, ec)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]interface{}
	if err := yamlUnmarshalForTest(out, &doc); err != nil {
		t.Fatal(err)
	}
	outputs := parseOutputs(doc["outputs"])
	if len(outputs) != 3 || outputs[0] != ec.Outputs[0] || outputs[1] != ec.Outputs[1] || outputs[2] != ec.Outputs[2] {
		t.Errorf("outputs = %+v", outputs)
	}
	if got := parseOBS(doc["obs"]); got != ec.OBS {
		t.Errorf("obs = %+v", got)
	}
	// an old config has neither key
	if len(parseOutputs(nil)) != 0 || parseOBS(nil) != defaultOBSConfig() {
		t.Error("missing keys should give defaults")
	}
}

func yamlUnmarshalForTest(b []byte, v interface{}) error { return yaml.Unmarshal(b, v) }

func TestOBSCloseDuringHelloAndAfterClose(t *testing.T) {
	// a server that completes the WebSocket upgrade but never says hello
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _, _ := w.(http.Hijacker).Hijack()
		defer c.Close()
		c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			wsAccept(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"))
		time.Sleep(3 * time.Second)
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p := 0
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	c := newOBSClient(OBSConfig{Enabled: true, Host: host, Port: p}, nil)
	time.Sleep(300 * time.Millisecond) // the client is waiting for hello now
	start := time.Now()
	c.Close()
	c.Close() // twice is safe
	if d := time.Since(start); d > time.Second {
		t.Errorf("Close took %v", d)
	}
	c.SetInputVolume("Mic", 0.5)
	c.lock.Lock()
	n := len(c.senders)
	c.lock.Unlock()
	if n != 0 {
		t.Errorf("a sender was started after Close (%d)", n)
	}
}
