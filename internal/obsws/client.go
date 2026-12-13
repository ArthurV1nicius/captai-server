// Package obsws é um cliente mínimo do obs-websocket v5.
package obsws

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// RequestError é uma resposta de erro do OBS.
type RequestError struct {
	Type    string
	Code    int
	Comment string
}

func (e *RequestError) Error() string {
	if e.Comment != "" {
		return fmt.Sprintf("OBS: %s falhou (%d): %s", e.Type, e.Code, e.Comment)
	}
	return fmt.Sprintf("OBS: %s falhou (%d)", e.Type, e.Code)
}

// CodeResourceNotFound é devolvido quando a fonte/cena não existe.
const CodeResourceNotFound = 600

// ErrAuth indica senha errada.
var ErrAuth = errors.New("senha do WebSocket do OBS incorreta")

type envelope struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

type response struct {
	RequestType   string `json:"requestType"`
	RequestID     string `json:"requestId"`
	RequestStatus struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment"`
	} `json:"requestStatus"`
	ResponseData json.RawMessage `json:"responseData"`
}

// Client é uma conexão com o OBS.
type Client struct {
	ws      *websocket.Conn
	wmu     sync.Mutex
	mu      sync.Mutex
	pending map[string]chan *response
	nextID  uint64
	done    chan struct{}
	events  chan struct{}
	err     error
}

// Assinaturas de eventos do obs-websocket.
const (
	EventScenes = 1 << 2 // criação, remoção e renomeação de cenas
	EventInputs = 1 << 3 // criação, remoção, renomeação e configurações de fontes
)

// Dial conecta e se identifica no OBS. subs escolhe os eventos recebidos
// (0 = nenhum); cada evento é sinalizado em Events().
func Dial(port int, password string, subs int) (*Client, error) {
	d := websocket.Dialer{
		HandshakeTimeout: 3 * time.Second,
		Subprotocols:     []string{"obswebsocket.json"},
	}
	ws, _, err := d.Dial(fmt.Sprintf("ws://127.0.0.1:%d", port), http.Header{})
	if err != nil {
		return nil, err
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello envelope
	if err := ws.ReadJSON(&hello); err != nil || hello.Op != 0 {
		ws.Close()
		if err == nil {
			err = errors.New("resposta inesperada do OBS")
		}
		return nil, err
	}
	var h struct {
		RPCVersion     int `json:"rpcVersion"`
		Authentication *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	_ = json.Unmarshal(hello.D, &h)
	ident := map[string]any{"rpcVersion": 1, "eventSubscriptions": subs}
	if h.Authentication != nil {
		ident["authentication"] = authString(password, h.Authentication.Salt, h.Authentication.Challenge)
	}
	if err := ws.WriteJSON(map[string]any{"op": 1, "d": ident}); err != nil {
		ws.Close()
		return nil, err
	}
	var idf envelope
	if err := ws.ReadJSON(&idf); err != nil {
		ws.Close()
		var ce *websocket.CloseError
		if errors.As(err, &ce) && ce.Code == 4009 {
			return nil, ErrAuth
		}
		return nil, err
	}
	if idf.Op != 2 {
		ws.Close()
		return nil, errors.New("o OBS não confirmou a identificação")
	}
	_ = ws.SetReadDeadline(time.Time{})
	c := &Client{ws: ws, pending: map[string]chan *response{}, done: make(chan struct{}), events: make(chan struct{}, 1)}
	go c.readLoop()
	return c, nil
}

func authString(password, salt, challenge string) string {
	h := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(h[:])
	h2 := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(h2[:])
}

func (c *Client) readLoop() {
	defer func() {
		c.mu.Lock()
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.mu.Unlock()
		close(c.done)
	}()
	for {
		var env envelope
		if err := c.ws.ReadJSON(&env); err != nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
			return
		}
		if env.Op == 5 {
			select {
			case c.events <- struct{}{}:
			default:
			}
			continue
		}
		if env.Op != 7 {
			continue
		}
		var r response
		if err := json.Unmarshal(env.D, &r); err != nil {
			continue
		}
		c.mu.Lock()
		ch := c.pending[r.RequestID]
		delete(c.pending, r.RequestID)
		c.mu.Unlock()
		if ch != nil {
			ch <- &r
		}
	}
}

// Events recebe um sinal quando chega um evento assinado (vários eventos
// seguidos viram um sinal só).
func (c *Client) Events() <-chan struct{} { return c.events }

// Done fecha quando a conexão cai.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close encerra a conexão.
func (c *Client) Close() { _ = c.ws.Close() }

// Request envia uma requisição e espera a resposta. out pode ser nil.
func (c *Client) Request(typ string, data any, out any) error {
	c.mu.Lock()
	c.nextID++
	id := strconv.FormatUint(c.nextID, 10)
	ch := make(chan *response, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	d := map[string]any{"requestType": typ, "requestId": id}
	if data != nil {
		d["requestData"] = data
	}
	c.wmu.Lock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := c.ws.WriteJSON(map[string]any{"op": 6, "d": d})
	c.wmu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return errors.New("conexão com o OBS caiu")
		}
		if !r.RequestStatus.Result {
			return &RequestError{Type: typ, Code: r.RequestStatus.Code, Comment: r.RequestStatus.Comment}
		}
		if out != nil && len(r.ResponseData) > 0 {
			return json.Unmarshal(r.ResponseData, out)
		}
		return nil
	case <-time.After(5 * time.Second):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("OBS não respondeu a %s", typ)
	}
}

// IsNotFound diz se o erro é "recurso não encontrado".
func IsNotFound(err error) bool {
	var re *RequestError
	return errors.As(err, &re) && re.Code == CodeResourceNotFound
}
