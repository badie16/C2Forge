package tasks

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Handler func(ctx context.Context, args map[string]string) (string, error)

type Registry struct {
	mu       sync.RWMutex
	handlers map[string]Handler
}

func NewRegistry() *Registry {
	r := &Registry{handlers: make(map[string]Handler)}
	r.RegisterDefaults()
	return r
}

func (r *Registry) Register(name string, h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[name] = h
}

func (r *Registry) Execute(ctx context.Context, name string, args map[string]string, timeout time.Duration) (string, error) {
	r.mu.RLock()
	h, ok := r.handlers[name]
	r.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("task %q not in whitelist", name)
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return h(ctx, args)
}

func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.handlers))
	for n := range r.handlers {
		names = append(names, n)
	}
	return names
}

func (r *Registry) RegisterDefaults() {
	r.Register("get_system_info", handleSystemInfo)
	r.Register("get_process_list", handleProcessList)
	r.Register("get_network_info", handleNetworkInfo)
	r.Register("ping", handlePing)
	r.Register("health_check", handleHealthCheck)
}

func handleSystemInfo(ctx context.Context, args map[string]string) (string, error) {
	return fmt.Sprintf("host=%s os=%s arch=%s", hostname(), runtime.GOOS, runtime.GOARCH), nil
}

func handleProcessList(ctx context.Context, args map[string]string) (string, error) {
	if runtime.GOOS == "windows" {
		out, err := exec.CommandContext(ctx, "tasklist").Output()
		return string(out), err
	}
	out, err := exec.CommandContext(ctx, "ps", "aux").Output()
	return string(out), err
}

func handleNetworkInfo(ctx context.Context, args map[string]string) (string, error) {
	if runtime.GOOS == "windows" {
		out, err := exec.CommandContext(ctx, "ipconfig").Output()
		return string(out), err
	}
	out, err := exec.CommandContext(ctx, "ip", "addr").Output()
	return string(out), err
}

func handlePing(ctx context.Context, args map[string]string) (string, error) {
	target := args["target"]
	if target == "" {
		target = "127.0.0.1"
	}
	count := args["count"]
	if count == "" {
		count = "4"
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "ping", "-n", count, target)
	} else {
		cmd = exec.CommandContext(ctx, "ping", "-c", count, target)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func handleHealthCheck(ctx context.Context, args map[string]string) (string, error) {
	return fmt.Sprintf("status=healthy uptime=%s", time.Now().Format(time.RFC3339)), nil
}

func hostname() string {
	h, _ := exec.Command("hostname").Output()
	return strings.TrimSpace(string(h))
}
