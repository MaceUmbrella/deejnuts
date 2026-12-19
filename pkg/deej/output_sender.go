package deej

import (
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	outputInterval   = 100 * time.Millisecond // at most one send per output in this time
	outputRetryAfter = time.Second            // wait before a failed send is tried again
)

// throttled sends the latest value it got, at most once per interval, from its own goroutine.
// submit never blocks, so the serial and slider path is never held up. The last value always
// goes out (trailing send). Errors are reported to onStatus only when they change.
type throttled struct {
	interval time.Duration
	retry    time.Duration // 0 = a failed value is not sent again
	send     func(v float32) error
	onStatus func(err error) // called when the state changes (nil = ok)

	ch   chan float32
	stop chan struct{}
	done chan struct{}
	once sync.Once

	statusLock sync.Mutex
	lastErr    string
	hadStatus  bool
}

func newThrottled(interval, retry time.Duration, send func(float32) error, onStatus func(error)) *throttled {
	t := &throttled{
		interval: interval,
		retry:    retry,
		send:     send,
		onStatus: onStatus,
		ch:       make(chan float32, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go func() {
		defer close(t.done)
		defer recoverCrash()
		t.loop()
	}()
	return t
}

// submit stores the newest value. An older value that was not sent yet is replaced
func (t *throttled) submit(v float32) {
	for {
		select {
		case t.ch <- v:
			return
		default:
		}
		select {
		case <-t.ch: // drop the older value
		default:
		}
	}
}

func (t *throttled) wait(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-t.stop:
		return false
	}
}

func (t *throttled) loop() {
	for {
		var v float32
		select {
		case v = <-t.ch:
		case <-t.stop:
			return
		}

		for {
			started := time.Now()
			err := t.send(v)
			t.report(err)

			if err != nil && t.retry > 0 {
				// try the same value again later, unless a newer one arrives first
				timer := time.NewTimer(t.retry)
				select {
				case nv := <-t.ch:
					timer.Stop()
					v = nv
				case <-timer.C:
				case <-t.stop:
					timer.Stop()
					return
				}
				continue
			}

			if rest := t.interval - time.Since(started); rest > 0 && !t.wait(rest) {
				return
			}
			break
		}
	}
}

func (t *throttled) report(err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	t.statusLock.Lock()
	changed := !t.hadStatus || msg != t.lastErr
	t.hadStatus = true
	t.lastErr = msg
	t.statusLock.Unlock()
	if changed && t.onStatus != nil {
		t.onStatus(err)
	}
}

// close stops the goroutine and waits for it
func (t *throttled) close() {
	t.once.Do(func() { close(t.stop) })
	<-t.done
}

// ---------- templates ----------

// renderTemplate puts the slider value into a url or body. {value} is 0-100, {value01} is 0.000-1.000
func renderTemplate(tpl string, v float32) string {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	pct := int(v*100 + 0.5)
	return strings.NewReplacer(
		"{value01}", strconv.FormatFloat(float64(v), 'f', 3, 32),
		"{value}", strconv.Itoa(pct),
	).Replace(tpl)
}

// ---------- http ----------

type httpOutput struct {
	cfg    OutputConfig
	client *http.Client
}

func newHTTPOutput(cfg OutputConfig) *httpOutput {
	return &httpOutput{cfg: cfg, client: &http.Client{Timeout: 3 * time.Second}}
}

func (h *httpOutput) send(v float32) error {
	method := h.cfg.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(renderTemplate(h.cfg.Body, v))
	}
	req, err := http.NewRequest(method, renderTemplate(h.cfg.URL, v), body)
	if err != nil {
		return err
	}
	if method == http.MethodPost {
		ct := "text/plain"
		if b := strings.TrimSpace(h.cfg.Body); strings.HasPrefix(b, "{") || strings.HasPrefix(b, "[") {
			ct = "application/json"
		}
		req.Header.Set("Content-Type", ct)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the server")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	return nil
}

// ---------- osc ----------

func oscPad(b []byte) []byte {
	b = append(b, 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// encodeOSC makes an OSC 1.0 message with one float32 argument
func encodeOSC(address string, v float32) []byte {
	out := oscPad([]byte(address))
	out = append(out, oscPad([]byte(",f"))...)
	bits := math.Float32bits(v)
	return append(out, byte(bits>>24), byte(bits>>16), byte(bits>>8), byte(bits))
}

type oscOutput struct {
	cfg  OutputConfig
	lock sync.Mutex
	conn net.Conn
}

func (o *oscOutput) send(v float32) error {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	o.lock.Lock()
	defer o.lock.Unlock()
	if o.conn == nil {
		c, err := net.DialTimeout("udp", o.cfg.Host, 2*time.Second)
		if err != nil {
			return fmt.Errorf("cannot use this host")
		}
		o.conn = c
	}
	_ = o.conn.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := o.conn.Write(encodeOSC(o.cfg.Address, v)); err != nil {
		o.conn.Close()
		o.conn = nil
		return fmt.Errorf("cannot send")
	}
	return nil
}

func (o *oscOutput) close() {
	o.lock.Lock()
	defer o.lock.Unlock()
	if o.conn != nil {
		o.conn.Close()
		o.conn = nil
	}
}

// ---------- runner: one output with its state ----------

// OutputStatus is what the settings window shows for one output
type OutputStatus struct {
	Index   int    `json:"index"`
	Slider  int    `json:"slider"`
	Type    string `json:"type"`
	State   string `json:"state"` // idle, ok, error
	Message string `json:"message"`
}

type outputRunner struct {
	cfg    OutputConfig
	th     *throttled
	closer func()

	lock  sync.Mutex
	state string
	msg   string
}

// newOutputRunner starts the sender of one output. logf is called when the error changes
func newOutputRunner(cfg OutputConfig, interval time.Duration, logf func(msg string, err error)) *outputRunner {
	r := &outputRunner{cfg: cfg, state: "idle"}
	var send func(float32) error
	var retry time.Duration
	switch cfg.Type {
	case outputTypeHTTP:
		send = newHTTPOutput(cfg).send
	case outputTypeOSC:
		o := &oscOutput{cfg: cfg}
		send, r.closer = o.send, o.close
	case outputTypeMQTT:
		m := newMQTTOutput(cfg)
		send, r.closer = m.send, m.close
		retry = outputRetryAfter
	default:
		send = func(float32) error { return fmt.Errorf("unknown type") }
	}
	r.th = newThrottled(interval, retry, send, func(err error) {
		r.lock.Lock()
		if err != nil {
			r.state, r.msg = "error", err.Error()
		} else {
			r.state, r.msg = "ok", ""
		}
		r.lock.Unlock()
		if logf != nil {
			logf(cfg.Type, err)
		}
	})
	return r
}

func (r *outputRunner) submit(v float32) { r.th.submit(v) }

func (r *outputRunner) status() (string, string) {
	r.lock.Lock()
	defer r.lock.Unlock()
	return r.state, r.msg
}

func (r *outputRunner) close() {
	r.th.close()
	if r.closer != nil {
		r.closer()
	}
}
