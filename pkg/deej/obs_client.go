package deej

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// obs-websocket 5 client. It connects when OBS is on, sets input volumes and lists inputs.
// When OBS is closed it tries again with a growing wait and says nothing but one status line.

const (
	obsMinBackoff  = 2 * time.Second
	obsMaxBackoff  = 30 * time.Second
	obsSendEvery   = 50 * time.Millisecond
	obsCallTimeout = 3 * time.Second
)

// ping every obsPingEvery while connected; no frame at all in obsDeadAfter means a dead connection
var (
	obsPingEvery = 15 * time.Second
	obsDeadAfter = 45 * time.Second
)

// obsAuth makes the authentication string from the password and the values OBS sent:
// base64(sha256(base64(sha256(password + salt)) + challenge))
func obsAuth(password, salt, challenge string) string {
	h1 := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(h1[:])
	h2 := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(h2[:])
}

type obsMessage struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

type obsClient struct {
	cfg  OBSConfig
	logf func(msg string, err error)

	lock      sync.Mutex
	ws        *wsConn
	connected bool
	status    string
	nextID    int
	waiting   map[string]chan json.RawMessage
	senders   map[string]*throttled
	closed    bool
	dialing   *wsConn // the connection while it is set up, so Close can end it

	stop chan struct{}
	done chan struct{}
}

func newOBSClient(cfg OBSConfig, logf func(string, error)) *obsClient {
	c := &obsClient{
		cfg:     cfg,
		logf:    logf,
		status:  "Not connected",
		waiting: map[string]chan json.RawMessage{},
		senders: map[string]*throttled{},
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go func() {
		defer close(c.done)
		defer recoverCrash()
		c.run()
	}()
	return c
}

func (c *obsClient) setStatus(s string) {
	c.lock.Lock()
	changed := c.status != s
	c.status = s
	c.lock.Unlock()
	if changed && c.logf != nil {
		c.logf(s, nil)
	}
}

// Status gives whether OBS is connected and a short text for the window
func (c *obsClient) Status() (bool, string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.connected, c.status
}

func (c *obsClient) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-c.stop:
		return false
	}
}

func (c *obsClient) run() {
	backoff := obsMinBackoff
	for {
		select {
		case <-c.stop:
			return
		default:
		}
		start := time.Now()
		err := c.session()
		c.lock.Lock()
		c.connected = false
		c.ws = nil
		for id, ch := range c.waiting {
			close(ch)
			delete(c.waiting, id)
		}
		c.lock.Unlock()
		if err != nil {
			c.setStatus(obsStatusText(err))
		}
		if time.Since(start) > obsMaxBackoff {
			backoff = obsMinBackoff // it was connected for a while
		}
		if !c.sleep(backoff) {
			return
		}
		if backoff *= 2; backoff > obsMaxBackoff {
			backoff = obsMaxBackoff
		}
	}
}

type obsAuthError struct{}

func (obsAuthError) Error() string { return "auth" }

func obsStatusText(err error) string {
	if _, ok := err.(obsAuthError); ok {
		return "Not connected: the password is not correct"
	}
	return "Not connected: OBS is not running, or WebSocket is off in OBS"
}

// session runs one connection until it ends
func (c *obsClient) session() error {
	ws, err := wsDial(c.cfg.addr(), "/", "obswebsocket.json", 3*time.Second)
	if err != nil {
		return err
	}
	defer ws.close()
	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		return fmt.Errorf("stopped")
	}
	c.dialing = ws
	c.lock.Unlock()

	// Hello
	_ = ws.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	raw, err := ws.readMessage()
	if err != nil {
		return err
	}
	var hello obsMessage
	if json.Unmarshal(raw, &hello) != nil || hello.Op != 0 {
		return fmt.Errorf("bad hello")
	}
	var hd struct {
		Authentication *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	_ = json.Unmarshal(hello.D, &hd)
	ident := map[string]interface{}{"rpcVersion": 1, "eventSubscriptions": 0}
	if hd.Authentication != nil {
		ident["authentication"] = obsAuth(c.cfg.Password, hd.Authentication.Salt, hd.Authentication.Challenge)
	}
	b, _ := json.Marshal(obsMessage{Op: 1, D: mustJSON(ident)})
	if err := ws.writeText(b); err != nil {
		return err
	}
	raw, err = ws.readMessage()
	if err != nil {
		if hd.Authentication != nil {
			return obsAuthError{} // OBS closes the connection when the password is wrong
		}
		return err
	}
	var idm obsMessage
	if json.Unmarshal(raw, &idm) != nil || idm.Op != 2 {
		return fmt.Errorf("bad identify answer")
	}
	_ = ws.conn.SetReadDeadline(time.Time{})

	c.lock.Lock()
	c.ws = ws
	c.connected = true
	c.lock.Unlock()
	c.setStatus("Connected")

	ws.idle = obsDeadAfter
	pingStop := make(chan struct{})
	defer close(pingStop)
	go func() {
		defer recoverCrash()
		t := time.NewTicker(obsPingEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if ws.writeFrame(0x9, nil) != nil {
					ws.conn.Close() // ends the read loop
					return
				}
			case <-pingStop:
				return
			case <-c.stop:
				return
			}
		}
	}()

	for {
		raw, err := ws.readMessage()
		if err != nil {
			return err
		}
		var m obsMessage
		if json.Unmarshal(raw, &m) != nil || m.Op != 7 {
			continue
		}
		var resp struct {
			RequestType   string `json:"requestType"`
			RequestID     string `json:"requestId"`
			RequestStatus struct {
				Result  bool   `json:"result"`
				Code    int    `json:"code"`
				Comment string `json:"comment"`
			} `json:"requestStatus"`
			ResponseData json.RawMessage `json:"responseData"`
		}
		if json.Unmarshal(m.D, &resp) != nil {
			continue
		}
		c.lock.Lock()
		ch := c.waiting[resp.RequestID]
		delete(c.waiting, resp.RequestID)
		c.lock.Unlock()
		if ch != nil {
			if resp.RequestStatus.Result {
				ch <- resp.ResponseData
			} else {
				close(ch)
			}
		} else if !resp.RequestStatus.Result && resp.RequestType == "SetInputVolume" && c.logf != nil {
			c.logf("OBS did not set the volume: "+resp.RequestStatus.Comment, fmt.Errorf("code %d", resp.RequestStatus.Code))
		}
	}
}

func mustJSON(v interface{}) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// request sends a request. With wait it returns the response data
func (c *obsClient) request(kind string, data interface{}, wait bool) (json.RawMessage, error) {
	c.lock.Lock()
	ws := c.ws
	if ws == nil || !c.connected {
		c.lock.Unlock()
		return nil, fmt.Errorf("OBS is not connected")
	}
	c.nextID++
	id := strconv.Itoa(c.nextID)
	var ch chan json.RawMessage
	if wait {
		ch = make(chan json.RawMessage, 1)
		c.waiting[id] = ch
	}
	c.lock.Unlock()

	msg := map[string]interface{}{"requestType": kind, "requestId": id}
	if data != nil {
		msg["requestData"] = data
	}
	b, _ := json.Marshal(obsMessage{Op: 6, D: mustJSON(msg)})
	if err := ws.writeText(b); err != nil {
		return nil, err
	}
	if !wait {
		return nil, nil
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("OBS did not answer")
		}
		return r, nil
	case <-time.After(obsCallTimeout):
		c.lock.Lock()
		delete(c.waiting, id)
		c.lock.Unlock()
		return nil, fmt.Errorf("OBS did not answer in time")
	case <-c.stop:
		return nil, fmt.Errorf("stopped")
	}
}

// Inputs lists the names of the inputs in OBS
func (c *obsClient) Inputs() ([]string, error) {
	r, err := c.request("GetInputList", nil, true)
	if err != nil {
		return nil, err
	}
	var d struct {
		Inputs []struct {
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal(r, &d); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(d.Inputs))
	for _, in := range d.Inputs {
		names = append(names, in.Name)
	}
	return names, nil
}

// SetInputVolume queues a volume (0..1) for an input. It never blocks
func (c *obsClient) SetInputVolume(name string, v float32) {
	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		return
	}
	th := c.senders[name]
	if th == nil {
		th = newThrottled(obsSendEvery, 0, func(v float32) error {
			_, err := c.request("SetInputVolume", map[string]interface{}{"inputName": name, "inputVolumeMul": clamp01(v)}, false)
			return err
		}, nil)
		c.senders[name] = th
	}
	c.lock.Unlock()
	th.submit(v)
}

func (c *obsClient) Close() {
	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		<-c.done
		return
	}
	c.closed = true
	close(c.stop)
	ws := c.dialing
	senders := c.senders
	c.senders = map[string]*throttled{}
	c.lock.Unlock()
	if ws != nil {
		ws.conn.Close() // ends the read loop, also while OBS is still saying hello
	}
	for _, th := range senders {
		th.close()
	}
	<-c.done
}
