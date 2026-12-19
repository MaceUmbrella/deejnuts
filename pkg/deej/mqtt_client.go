package deej

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// A small MQTT 3.1.1 client: connect, publish with QoS 0, keep alive, disconnect.
// It reconnects with a growing wait when the broker is not there.

const (
	mqttKeepAlive    = 60 // seconds, sent in CONNECT
	mqttPingEvery    = 30 * time.Second
	mqttDialTimeout  = 3 * time.Second
	mqttMinBackoff   = time.Second
	mqttMaxBackoff   = 30 * time.Second
	mqttMaxRemaining = 1 << 20
	mqttMaxString    = 65535 // longest text in a packet (2-byte length)
)

// mqttAppendString adds a 2-byte length and the text
func mqttAppendString(b []byte, s string) []byte {
	b = append(b, byte(len(s)>>8), byte(len(s)))
	return append(b, s...)
}

// mqttRemaining encodes the "remaining length" of a packet
func mqttRemaining(n int) []byte {
	var out []byte
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		out = append(out, d)
		if n == 0 {
			return out
		}
	}
}

func mqttPacket(first byte, body []byte) []byte {
	out := append([]byte{first}, mqttRemaining(len(body))...)
	return append(out, body...)
}

// encodeMQTTConnect makes a CONNECT packet (clean session)
func encodeMQTTConnect(clientID, username, password string) []byte {
	var flags byte = 0x02 // clean session
	if username != "" {
		flags |= 0x80
		if password != "" {
			flags |= 0x40
		}
	}
	body := mqttAppendString(nil, "MQTT")
	body = append(body, 4, flags, byte(mqttKeepAlive>>8), byte(mqttKeepAlive&0xff))
	body = mqttAppendString(body, clientID)
	if username != "" {
		body = mqttAppendString(body, username)
		if password != "" {
			body = mqttAppendString(body, password)
		}
	}
	return mqttPacket(0x10, body)
}

// encodeMQTTPublish makes a PUBLISH packet with QoS 0. A topic over 65535 bytes is an error
func encodeMQTTPublish(topic string, payload []byte, retain bool) ([]byte, error) {
	if len(topic) > mqttMaxString {
		return nil, fmt.Errorf("the topic is too long")
	}
	first := byte(0x30)
	if retain {
		first |= 0x01
	}
	body := mqttAppendString(nil, topic)
	body = append(body, payload...)
	return mqttPacket(first, body), nil
}

var (
	mqttPingReq    = []byte{0xC0, 0x00}
	mqttDisconnect = []byte{0xE0, 0x00}
)

// readMQTTPacket reads one packet: its first byte and its body
func readMQTTPacket(r *bufio.Reader) (byte, []byte, error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	n, mult := 0, 1
	for i := 0; ; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		n += int(b&0x7f) * mult
		if b&0x80 == 0 {
			break
		}
		if i >= 3 {
			return 0, nil, fmt.Errorf("bad packet length")
		}
		mult *= 128
	}
	if n > mqttMaxRemaining {
		return 0, nil, fmt.Errorf("packet too big")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return first, body, nil
}

type mqttOutput struct {
	cfg OutputConfig

	lock      sync.Mutex
	conn      net.Conn
	gen       int
	nextTry   time.Time
	backoff   time.Duration
	closed    bool
	stopPings chan struct{}
}

func newMQTTOutput(cfg OutputConfig) *mqttOutput {
	return &mqttOutput{cfg: cfg}
}

// connectLocked opens the connection. Callers hold m.lock
func (m *mqttOutput) connectLocked() error {
	if m.closed {
		return fmt.Errorf("stopped")
	}
	if time.Now().Before(m.nextTry) {
		return fmt.Errorf("cannot reach the broker")
	}
	fail := func(err error) error {
		if m.backoff == 0 {
			m.backoff = mqttMinBackoff
		} else if m.backoff *= 2; m.backoff > mqttMaxBackoff {
			m.backoff = mqttMaxBackoff
		}
		m.nextTry = time.Now().Add(m.backoff)
		return err
	}

	c, err := net.DialTimeout("tcp", m.cfg.Broker, mqttDialTimeout)
	if err != nil {
		return fail(fmt.Errorf("cannot reach the broker"))
	}
	_ = c.SetDeadline(time.Now().Add(mqttDialTimeout))
	id := "deej-" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36)
	if _, err := c.Write(encodeMQTTConnect(id, m.cfg.Username, m.cfg.Password)); err != nil {
		c.Close()
		return fail(fmt.Errorf("the broker closed the connection"))
	}
	br := bufio.NewReader(c)
	first, body, err := readMQTTPacket(br)
	if err != nil || first>>4 != 2 || len(body) < 2 {
		c.Close()
		return fail(fmt.Errorf("the broker did not accept the connection"))
	}
	if body[1] != 0 {
		c.Close()
		switch body[1] {
		case 4, 5:
			return fail(fmt.Errorf("the broker refused the user name or password"))
		}
		return fail(fmt.Errorf("the broker refused the connection (code %d)", body[1]))
	}
	_ = c.SetDeadline(time.Time{})

	m.conn = c
	m.gen++
	m.backoff, m.nextTry = 0, time.Time{}
	stop := make(chan struct{})
	m.stopPings = stop
	gen := m.gen
	go func() {
		defer recoverCrash()
		// read until the connection ends (ping answers and other packets are ignored)
		for {
			if _, _, err := readMQTTPacket(br); err != nil {
				break
			}
		}
		m.drop(gen)
	}()
	go func() {
		defer recoverCrash()
		tk := time.NewTicker(mqttPingEvery)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				m.lock.Lock()
				if m.conn == c {
					_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
					_, _ = c.Write(mqttPingReq)
				}
				m.lock.Unlock()
			case <-stop:
				return
			}
		}
	}()
	return nil
}

// drop closes the connection of one generation
func (m *mqttOutput) drop(gen int) {
	m.lock.Lock()
	defer m.lock.Unlock()
	if m.gen == gen && m.conn != nil {
		m.dropLocked()
	}
}

func (m *mqttOutput) dropLocked() {
	if m.stopPings != nil {
		close(m.stopPings)
		m.stopPings = nil
	}
	if m.conn != nil {
		m.conn.Close()
		m.conn = nil
	}
}

func (m *mqttOutput) send(v float32) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	if m.conn == nil {
		if err := m.connectLocked(); err != nil {
			return err
		}
	}
	payload := []byte(strconv.Itoa(int(clamp01(v)*100 + 0.5)))
	_ = m.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	pkt, err := encodeMQTTPublish(m.cfg.Topic, payload, m.cfg.Retain)
	if err != nil {
		return err
	}
	if _, err := m.conn.Write(pkt); err != nil {
		m.dropLocked()
		return fmt.Errorf("the connection to the broker was lost")
	}
	return nil
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// close sends DISCONNECT and closes the connection
func (m *mqttOutput) close() {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.closed = true
	if m.conn != nil {
		_ = m.conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = m.conn.Write(mqttDisconnect)
		m.dropLocked()
	}
}
