// Package api: kleine lokale HTTP-Schnittstelle fuer die Web-UI (api.cgi).
// Live-Werte und Diagnose MUESSEN ueber den laufenden Dienst gehen, weil er
// der einzige Besitzer der seriellen Schnittstellen ist - ein zweiter
// Prozess (z.B. ein CGI-Skript) am selben Bus wuerde Antworten verfaelschen.
//
// Absicherung: lauscht standardmaessig nur auf 127.0.0.1 und verlangt
// zusaetzlich das Token aus api.token (Header X-MiraiBus-Token), damit
// andere lokale Prozesse nicht ungefragt auf den Bus schreiben koennen.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"miraibus/internal/bus"
)

type Server struct {
	reg   *bus.Registry
	ports map[string]*bus.Port
	token string
	srv   *http.Server
}

func New(listen, token string, reg *bus.Registry, ports []*bus.Port) *Server {
	s := &Server{reg: reg, ports: map[string]*bus.Port{}, token: token}
	for _, p := range ports {
		s.ports[p.ID()] = p
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.auth(s.status))
	mux.HandleFunc("POST /diag/read", s.auth(s.diagRead))
	mux.HandleFunc("POST /diag/write", s.auth(s.diagWrite))
	mux.HandleFunc("POST /diag/scan", s.auth(s.scanStart))
	mux.HandleFunc("GET /diag/scan", s.auth(s.scanStatus))
	s.srv = &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	return s
}

func (s *Server) Run(ctx context.Context) {
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		s.srv.Shutdown(sctx)
	}()
	log.Printf("api: lausche auf %s", s.srv.Addr)
	if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("api: %v - Web-UI zeigt keine Live-Werte/Diagnose", err)
	}
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-MiraiBus-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "nicht autorisiert"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func (s *Server) port(w http.ResponseWriter, id string) *bus.Port {
	p, ok := s.ports[id]
	if !ok {
		fail(w, http.StatusOK, "Port \""+id+"\" ist nicht aktiv - zuerst auf der Seite \"Ports\" aktivieren und speichern")
		return nil
	}
	return p
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	data, err := s.reg.JSON()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(data)
}

type diagReadBody struct {
	Port string `json:"port"`
	bus.ReadRequest
}

func (s *Server) diagRead(w http.ResponseWriter, r *http.Request) {
	var b diagReadBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "Anfrage nicht lesbar")
		return
	}
	p := s.port(w, b.Port)
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, err := p.Read(ctx, b.ReadRequest)
	if err != nil {
		fail(w, http.StatusOK, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

type diagWriteBody struct {
	Port string `json:"port"`
	bus.WriteRequest
}

func (s *Server) diagWrite(w http.ResponseWriter, r *http.Request) {
	var b diagWriteBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "Anfrage nicht lesbar")
		return
	}
	p := s.port(w, b.Port)
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := p.Write(ctx, b.WriteRequest); err != nil {
		fail(w, http.StatusOK, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type scanBody struct {
	Port string `json:"port"`
	bus.ScanRequest
}

func (s *Server) scanStart(w http.ResponseWriter, r *http.Request) {
	var b scanBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "Anfrage nicht lesbar")
		return
	}
	p := s.port(w, b.Port)
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := p.StartScan(ctx, b.ScanRequest); err != nil {
		fail(w, http.StatusOK, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) scanStatus(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("port")
	if s.port(w, id) == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan": s.reg.Scan(id)})
}
