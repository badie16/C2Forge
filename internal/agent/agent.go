package agent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/c2forge/c2forge/internal/protocol"
	"github.com/c2forge/c2forge/internal/tasks"
	"github.com/c2forge/c2forge/internal/transport"
	"github.com/c2forge/c2forge/pkg/config"
)

type Agent struct {
	id        string
	cfg       *config.Config
	log       *slog.Logger
	registry  *tasks.Registry
	codec     protocol.Codec
	mu        sync.Mutex
	transport transport.Transport
	connected bool
	stopCh    chan struct{}
}

func New(cfg *config.Config, log *slog.Logger) *Agent {
	if log == nil {
		log = slog.Default()
	}
	return &Agent{
		id:       generateAgentID(),
		cfg:      cfg,
		log:      log,
		registry: tasks.NewRegistry(),
		codec:    protocol.CodecFor(protocol.Encoding(cfg.Agent.Encoding)),
		stopCh:   make(chan struct{}),
	}
}

func (a *Agent) encode(m *protocol.Message) ([]byte, error) {
	return a.codec.Encode(m)
}

func (a *Agent) ID() string { return a.id }

func (a *Agent) Run() error {
	backoff := time.Duration(a.cfg.Agent.InitialBackoff) * time.Second
	maxBackoff := time.Duration(a.cfg.Agent.MaxBackoff) * time.Second

	for {
		select {
		case <-a.stopCh:
			return nil
		default:
		}

		err := a.connectAndServe()
		if err != nil {
			a.log.Error("connection failed", "error", err, "backoff", backoff)
		}

		select {
		case <-a.stopCh:
			return nil
		case <-time.After(backoff):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (a *Agent) connectAndServe() error {
	tlsCfg, err := a.tlsConfig()
	if err != nil {
		return err
	}

	addr := a.cfg.Agent.ServerAddr
	var t transport.Transport

	switch a.cfg.Agent.Transport {
	case "tcp":
		t, err = transport.NewTCPTransport(addr, tlsCfg)
	case "ws":
		scheme := "ws"
		if tlsCfg != nil {
			scheme = "wss"
		}
		t, err = transport.NewWSTransport(fmt.Sprintf("%s://%s/ws", scheme, addr), tlsCfg, a.cfg.Security.AuthToken)
	default:
		return fmt.Errorf("unsupported transport: %s", a.cfg.Agent.Transport)
	}
	if err != nil {
		return err
	}

	a.mu.Lock()
	a.transport = t
	a.connected = true
	a.mu.Unlock()

	defer func() {
		t.Close()
		a.mu.Lock()
		a.connected = false
		a.mu.Unlock()
	}()

	if err := a.register(); err != nil {
		return fmt.Errorf("register: %w", err)
	}

	return a.serve()
}

func (a *Agent) register() error {
	payload, _ := json.Marshal(protocol.RegisterPayload{
		Hostname: hostname(),
		OS:       goos(),
		Arch:     goarch(),
		Version:  "1.0.0",
	})
	msg := protocol.New(protocol.TypeRegister, a.id)
	msg.Payload = payload

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	data, _ := a.encode(msg)
	if err := a.transport.Send(ctx, data); err != nil {
		return err
	}

	resp, err := a.transport.Receive(ctx)
	if err != nil {
		return err
	}
	decoded, err := protocol.DecodeAuto(resp)
	if err != nil {
		return err
	}
	if decoded.Type == protocol.TypeError {
		return fmt.Errorf("registration rejected: %s", string(decoded.Payload))
	}
	a.log.Info("registered with server", "agent_id", a.id)
	return nil
}

func (a *Agent) serve() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hbDone := make(chan struct{})
	go a.heartbeatLoop(ctx, hbDone)
	defer close(hbDone)

	for {
		data, err := a.transport.Receive(ctx)
		if err != nil {
			return fmt.Errorf("receive: %w", err)
		}

		msg, err := protocol.DecodeAuto(data)
		if err != nil {
			a.log.Warn("invalid message", "error", err)
			continue
		}

		switch msg.Type {
		case protocol.TypeTaskAssign:
			go a.handleTask(msg)
		case protocol.TypeAck:
			a.log.Debug("ack received", "id", msg.ID)
		default:
			a.log.Debug("unhandled message type", "type", msg.Type)
		}
	}
}

func (a *Agent) heartbeatLoop(ctx context.Context, done chan struct{}) {
	ticker := time.NewTicker(time.Duration(a.cfg.Agent.HeartbeatEvery) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			payload, _ := json.Marshal(protocol.HeartbeatPayload{
				Uptime:   int64(time.Since(startTime).Seconds()),
				Hostname: hostname(),
				OS:       goos(),
				Arch:     goarch(),
				Version:  "1.0.0",
			})
			msg := protocol.New(protocol.TypeHeartbeat, a.id)
			msg.Payload = payload

			sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			data, _ := a.encode(msg)
			if err := a.transport.Send(sendCtx, data); err != nil {
				a.log.Warn("heartbeat send failed", "error", err)
			}
			cancel()
		}
	}
}

func (a *Agent) handleTask(msg *protocol.Message) {
	var task protocol.TaskAssignPayload
	if err := json.Unmarshal(msg.Payload, &task); err != nil {
		a.log.Error("invalid task payload", "error", err)
		return
	}

	a.log.Info("executing task", "task_id", task.TaskID, "command", task.Command)

	timeout := 30 * time.Second
	if task.Timeout > 0 {
		timeout = time.Duration(task.Timeout) * time.Second
	}

	start := time.Now()
	output, err := a.registry.Execute(context.Background(), task.Command, task.Arguments, timeout)
	duration := time.Since(start)

	result := protocol.TaskResultPayload{
		TaskID:    task.TaskID,
		AgentID:   a.id,
		Success:   err == nil,
		Output:    output,
		Duration:  duration.Milliseconds(),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	if err != nil {
		result.Error = err.Error()
	}

	payload, _ := json.Marshal(result)
	resp := protocol.New(protocol.TypeTaskResult, a.id)
	resp.TaskID = task.TaskID
	resp.Payload = payload

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	data, _ := a.encode(resp)
	if err := a.transport.Send(ctx, data); err != nil {
		a.log.Error("failed to send task result", "error", err)
	}
}

func (a *Agent) Stop() {
	close(a.stopCh)
}

func (a *Agent) tlsConfig() (*tls.Config, error) {
	if a.cfg.Agent.TLSSkipVerify {
		return &tls.Config{InsecureSkipVerify: true}, nil
	}
	if a.cfg.Server.TLSEnabled {
		return &tls.Config{}, nil
	}
	return nil, nil
}

var startTime = time.Now()

func generateAgentID() string {
	return fmt.Sprintf("agent-%d", time.Now().UnixNano())
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

func goos() string   { return runtime.GOOS }
func goarch() string { return runtime.GOARCH }
