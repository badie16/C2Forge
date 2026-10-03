package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/badie16/c2forge/internal/metrics"
	"github.com/badie16/c2forge/internal/protocol"
	"github.com/badie16/c2forge/internal/storage"
	"github.com/badie16/c2forge/pkg/config"
)

type Server struct {
	cfg       *config.Config
	log       *slog.Logger
	storage   *storage.Store
	agents    map[string]*AgentSession
	taskQueue chan *protocol.Message
	limiter   *rateLimiter
	mu        sync.RWMutex
}

// rateLimiter is a fixed-window per-IP limiter (stdlib only).
type rateLimiter struct {
	perMinute int
	mu        sync.Mutex
	buckets   map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func newRateLimiter(perMinute int) *rateLimiter {
	return &rateLimiter{perMinute: perMinute, buckets: make(map[string]*bucket)}
}

func (l *rateLimiter) allow(ip string) bool {
	if l.perMinute <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	// Opportunistic purge to bound memory.
	if len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if now.After(b.reset) {
				delete(l.buckets, k)
			}
		}
	}
	b, ok := l.buckets[ip]
	if !ok || now.After(b.reset) {
		l.buckets[ip] = &bucket{count: 1, reset: now.Add(time.Minute)}
		return true
	}
	if b.count >= l.perMinute {
		return false
	}
	b.count++
	return true
}

type AgentSession struct {
	ID       string                 `json:"id"`
	Hostname string                 `json:"hostname"`
	OS       string                 `json:"os"`
	Arch     string                 `json:"arch"`
	Version  string                 `json:"version"`
	IP       string                 `json:"ip,omitempty"`
	LastSeen time.Time              `json:"last_seen"`
	Online   bool                   `json:"online"`
	Send     chan *protocol.Message `json:"-"`
}

func New(cfg *config.Config, log *slog.Logger, store *storage.Store) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		cfg:       cfg,
		log:       log,
		storage:   store,
		agents:    make(map[string]*AgentSession),
		taskQueue: make(chan *protocol.Message, cfg.Server.TaskQueueSize),
		limiter:   newRateLimiter(cfg.Server.RateLimit),
	}
}

// routes builds the mux shared by Run and tests.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/agents", s.handleAgents)
	mux.HandleFunc("/api/v1/tasks", s.handleTasks)
	mux.HandleFunc("/api/v1/results", s.handleResults)
	mux.HandleFunc("/api/v1/dashboard", s.handleDashboard)
	mux.HandleFunc("/ws", s.handleWebSocket)
	mux.HandleFunc("/health", s.handleHealth)
	if s.cfg.Server.MetricsEnabled {
		mux.Handle("/metrics", promhttp.Handler())
	}
	return s.rateLimit(mux)
}

func (s *Server) Run(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Server.Host, s.cfg.Server.Port)
	s.log.Info("server starting", "addr", addr, "transport", s.cfg.Server.Transport)

	srv := &http.Server{Addr: addr, Handler: s.routes()}

	go s.processTaskQueue(ctx)
	go s.reaper(ctx)

	errCh := make(chan error, 1)
	go func() {
		var err error
		if s.cfg.Server.TLSEnabled {
			err = srv.ListenAndServeTLS(s.cfg.Server.TLSCert, s.cfg.Server.TLSKey)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	list := make([]*AgentSession, 0, len(s.agents))
	for _, a := range s.agents {
		list = append(list, a)
	}
	s.mu.RUnlock()
	if err := json.NewEncoder(w).Encode(list); err != nil {
		s.log.Warn("encode agents response", "error", err)
	}
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tasks := s.storage.GetTasks()
		if err := json.NewEncoder(w).Encode(tasks); err != nil {
			s.log.Warn("encode tasks response", "error", err)
		}
	case http.MethodPost:
		var req struct {
			AgentID   string            `json:"agent_id"`
			Command   string            `json:"command"`
			Arguments map[string]string `json:"arguments,omitempty"`
			Timeout   int               `json:"timeout_seconds,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		taskID := fmt.Sprintf("task-%d", time.Now().UnixNano())
		payload, _ := json.Marshal(protocol.TaskAssignPayload{
			TaskID:    taskID,
			Command:   req.Command,
			Arguments: req.Arguments,
			Timeout:   req.Timeout,
		})
		msg := protocol.New(protocol.TypeTaskAssign, "")
		msg.AgentID = req.AgentID
		msg.TaskID = taskID
		msg.Payload = payload

		s.mu.RLock()
		agent, ok := s.agents[req.AgentID]
		s.mu.RUnlock()
		if !ok || !agent.Online {
			http.Error(w, "agent not found or offline", http.StatusNotFound)
			return
		}

		select {
		case agent.Send <- msg:
			metrics.TasksTotal.Inc()
			s.storage.AddTask(storage.Task{
				ID:        taskID,
				AgentID:   req.AgentID,
				Command:   req.Command,
				Status:    "queued",
				CreatedAt: time.Now(),
			})
			w.WriteHeader(http.StatusAccepted)
			if err := json.NewEncoder(w).Encode(map[string]string{"task_id": taskID}); err != nil {
				s.log.Warn("encode task response", "error", err)
			}
		default:
			http.Error(w, "agent send buffer full", http.StatusServiceUnavailable)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	results := s.storage.GetResults()
	if err := json.NewEncoder(w).Encode(results); err != nil {
		s.log.Warn("encode results response", "error", err)
	}
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	if _, err := w.Write([]byte(dashboardHTML)); err != nil {
		s.log.Warn("write dashboard", "error", err)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		s.log.Warn("encode health response", "error", err)
	}
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("Authorization")
	if token != "Bearer "+s.cfg.Security.AuthToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.log.Error("ws upgrade failed", "error", err)
		return
	}
	defer conn.Close()

	s.handleWSAgent(conn)
}

func (s *Server) handleWSAgent(conn *websocket.Conn) {
	var agentID string
	ip := ""
	if addr := conn.UnderlyingConn().RemoteAddr(); addr != nil {
		ip = addr.String()
	}
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			if agentID != "" {
				s.setOffline(agentID)
			}
			return
		}

		msg, err := protocol.DecodeAuto(data)
		if err != nil {
			continue
		}

		switch msg.Type {
		case protocol.TypeRegister:
			agentID = s.handleRegister(conn, msg, ip)
		case protocol.TypeHeartbeat:
			s.handleHeartbeat(msg)
			s.ackToAgent(msg.AgentID, msg.ID)
		case protocol.TypeTaskResult:
			s.handleTaskResult(msg)
			s.ackToAgent(msg.AgentID, msg.ID)
		}
	}
}

// ackToAgent looks up the session and confirms receipt.
func (s *Server) ackToAgent(agentID, messageID string) {
	s.mu.RLock()
	session, ok := s.agents[agentID]
	s.mu.RUnlock()
	if ok {
		s.sendAck(session, messageID)
	}
}

func (s *Server) handleRegister(conn *websocket.Conn, msg *protocol.Message, ip string) string {
	var p protocol.RegisterPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		s.log.Warn("invalid register payload", "error", err)
		return ""
	}

	session := &AgentSession{
		ID:       msg.AgentID,
		Hostname: p.Hostname,
		OS:       p.OS,
		Arch:     p.Arch,
		Version:  p.Version,
		IP:       ip,
		LastSeen: time.Now(),
		Online:   true,
		Send:     make(chan *protocol.Message, 100),
	}

	s.mu.Lock()
	s.agents[msg.AgentID] = session
	s.mu.Unlock()

	s.storage.AddAgent(storage.Agent{
		ID:       msg.AgentID,
		Hostname: p.Hostname,
		OS:       p.OS,
		Arch:     p.Arch,
		Version:  p.Version,
		IP:       ip,
		LastSeen: time.Now(),
		Online:   true,
	})

	metrics.ConnectionsTotal.Inc()
	s.updateOnlineGauge()
	s.log.Info("agent registered", "id", msg.AgentID, "host", p.Hostname, "ip", ip)

	ack := protocol.New(protocol.TypeRegisterAck, msg.AgentID)
	data, _ := ack.Encode()
	if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		s.log.Warn("register ack send failed", "error", err)
		return ""
	}

	go s.pumpAgent(conn, session)
	return msg.AgentID
}

func (s *Server) pumpAgent(conn *websocket.Conn, session *AgentSession) {
	for msg := range session.Send {
		data, _ := msg.Encode()
		if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
			return
		}
	}
}

func (s *Server) handleHeartbeat(msg *protocol.Message) {
	s.mu.Lock()
	if a, ok := s.agents[msg.AgentID]; ok {
		a.LastSeen = time.Now()
		a.Online = true
	}
	s.mu.Unlock()
	s.storage.UpdateAgentLastSeen(msg.AgentID, time.Now())
}

func (s *Server) handleTaskResult(msg *protocol.Message) {
	var result protocol.TaskResultPayload
	if err := json.Unmarshal(msg.Payload, &result); err != nil {
		s.log.Warn("invalid task result payload", "error", err)
		return
	}
	s.storage.AddResult(storage.Result{
		TaskID:   result.TaskID,
		AgentID:  result.AgentID,
		Success:  result.Success,
		Output:   result.Output,
		Error:    result.Error,
		Duration: result.Duration,
	})
	s.storage.UpdateTaskStatus(result.TaskID, "completed")
	if result.Success {
		metrics.TasksSucceeded.Inc()
	} else {
		metrics.TasksFailed.Inc()
	}
	metrics.TaskDuration.Observe(float64(result.Duration) / 1000.0)
	s.log.Info("task completed", "task_id", result.TaskID, "agent", result.AgentID)
}

func (s *Server) setOffline(agentID string) {
	s.mu.Lock()
	if a, ok := s.agents[agentID]; ok {
		a.Online = false
		close(a.Send)
		delete(s.agents, agentID)
	}
	s.mu.Unlock()
	s.storage.UpdateAgentStatus(agentID, false)
	s.updateOnlineGauge()
	s.log.Info("agent disconnected", "id", agentID)
}

func (s *Server) processTaskQueue(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.taskQueue:
			s.mu.RLock()
			agent, ok := s.agents[msg.AgentID]
			s.mu.RUnlock()
			if ok && agent.Online {
				select {
				case agent.Send <- msg:
				default:
				}
			}
		}
	}
}

func (s *Server) reaper(ctx context.Context) {
	interval := 30 * time.Second
	if ttl := time.Duration(s.cfg.Server.HeartbeatTTL) * time.Second; ttl < interval {
		interval = ttl / 2
		if interval < time.Second {
			interval = time.Second
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ttl := time.Duration(s.cfg.Server.HeartbeatTTL) * time.Second
			s.mu.Lock()
			for id, a := range s.agents {
				if time.Since(a.LastSeen) > ttl {
					a.Online = false
					close(a.Send)
					delete(s.agents, id)
					s.storage.UpdateAgentStatus(id, false)
					s.log.Warn("agent timed out", "id", id)
				}
			}
			s.mu.Unlock()
			s.updateOnlineGauge()
		}
	}
}

func (s *Server) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !s.limiter.allow(ip) {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) updateOnlineGauge() {
	s.mu.RLock()
	n := 0
	for _, a := range s.agents {
		if a.Online {
			n++
		}
	}
	s.mu.RUnlock()
	metrics.AgentsOnline.Set(float64(n))
}

// sendAck confirms receipt of an agent message (non-blocking).
func (s *Server) sendAck(session *AgentSession, messageID string) {
	payload, _ := json.Marshal(protocol.AckPayload{MessageID: messageID, Status: "ok"})
	ack := protocol.New(protocol.TypeAck, session.ID)
	ack.Payload = payload
	select {
	case session.Send <- ack:
	default:
	}
}

const dashboardHTML = `<!DOCTYPE html>
<html><head><title>C2Forge Dashboard</title>
<style>
body{font-family:monospace;background:#1a1a2e;color:#eee;padding:20px}
table{border-collapse:collapse;width:100%}
th,td{border:1px solid #444;padding:8px;text-align:left}
th{background:#16213e}
.online{color:#4ecca3}.offline{color:#e94560}
</style></head><body>
<h1>C2Forge Dashboard</h1>
<h2>Agents</h2>
<table id="agents"><tr><th>ID</th><th>Hostname</th><th>OS</th><th>Arch</th><th>Version</th><th>Status</th><th>Last Seen</th></tr></table>
<h2>Results</h2>
<table id="results"><tr><th>Task ID</th><th>Agent</th><th>Success</th><th>Duration</th><th>Output</th></tr></table>
<script>
async function refresh(){
const a=await fetch('/api/v1/agents').then(r=>r.json());
document.getElementById('agents').innerHTML='<tr><th>ID</th><th>Hostname</th><th>OS</th><th>Arch</th><th>Version</th><th>Status</th><th>Last Seen</th></tr>'+
a.map(x=>'<tr><td>'+x.id+'</td><td>'+x.hostname+'</td><td>'+x.os+'</td><td>'+x.arch+'</td><td>'+x.version+'</td><td class="'+(x.online?'online':'offline')+'">'+(x.online?'online':'offline')+'</td><td>'+new Date(x.last_seen).toLocaleString()+'</td></tr>').join('');
const r=await fetch('/api/v1/results').then(r=>r.json());
document.getElementById('results').innerHTML='<tr><th>Task ID</th><th>Agent</th><th>Success</th><th>Duration</th><th>Output</th></tr>'+
r.map(x=>'<tr><td>'+x.task_id+'</td><td>'+x.agent_id+'</td><td>'+x.success+'</td><td>'+x.duration_ms+'ms</td><td>'+(x.output||'').substring(0,100)+'</td></tr>').join('');
}
refresh();setInterval(refresh,5000);
</script></body></html>`
