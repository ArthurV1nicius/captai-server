// Package rtmp implementa um servidor RTMP mínimo que só recebe e repassa
// pacotes, sem GOP cache e sem buffer.
package rtmp

import (
	"errors"
	"net"
	"sync"
)

// Server aceita conexões RTMP.
type Server struct {
	hub *Hub

	// Logf recebe mensagens de log. Opcional.
	Logf func(format string, args ...any)

	mu       sync.Mutex
	ln       net.Listener
	conns    map[*conn]struct{}
	password string
}

// SetPassword define a senha exigida de quem publica (vazio = sem senha).
// Ela vai no endereço do aparelho: rtmp://IP:1935/live/nome?senha=...
// (também aceita chave=, key= e pass=). Quem só lê (o OBS) não precisa dela.
func (s *Server) SetPassword(p string) {
	s.mu.Lock()
	s.password = p
	s.mu.Unlock()
}

func (s *Server) passwordOK(given string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.password == "" || given == s.password
}

// NewServer cria um servidor ligado ao hub.
func NewServer(hub *Hub) *Server {
	return &Server{hub: hub, conns: map[*conn]struct{}{}}
}

// Hub devolve o hub do servidor.
func (s *Server) Hub() *Hub { return s.hub }

func (s *Server) logf(format string, args ...any) {
	if f := s.Logf; f != nil {
		f(format, args...)
	}
}

// Listen começa a aceitar conexões em addr (ex.: ":1935"). Se já estava
// escutando em outra porta, a anterior é fechada; as conexões abertas continuam.
func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.mu.Lock()
	old := s.ln
	s.ln = ln
	s.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	go s.acceptLoop(ln)
	s.logf("servidor escutando em %s", ln.Addr())
	return nil
}

func (s *Server) acceptLoop(ln net.Listener) {
	for {
		nc, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			s.logf("accept: %v", err)
			return
		}
		c := newConn(s, nc)
		s.mu.Lock()
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		go c.serve()
	}
}

func (s *Server) removeConn(c *conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

// Close fecha a porta e todas as conexões.
func (s *Server) Close() {
	s.mu.Lock()
	ln := s.ln
	s.ln = nil
	conns := make([]*conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		_ = c.nc.Close()
	}
}
