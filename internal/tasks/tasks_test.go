package tasks

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWhitelistExecution(t *testing.T) {
	r := NewRegistry()
	ctx := context.Background()

	tests := []struct {
		name    string
		command string
		wantErr bool
	}{
		{"system_info", "get_system_info", false},
		{"health_check", "health_check", false},
		{"ping", "ping", false},
		{"unknown_task", "rm -rf /", true},
		{"not_whitelisted", "shell", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := r.Execute(ctx, tt.command, nil, 5*time.Second)
			if (err != nil) != tt.wantErr {
				t.Errorf("Execute(%s) error = %v, wantErr %v", tt.command, err, tt.wantErr)
			}
		})
	}
}

func TestListContainsDefaults(t *testing.T) {
	r := NewRegistry()
	list := r.List()
	expected := []string{"get_system_info", "get_process_list", "get_network_info", "ping", "health_check"}
	for _, e := range expected {
		found := false
		for _, l := range list {
			if l == e {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected task %q in list %v", e, list)
		}
	}
}

func TestCustomTaskRegistration(t *testing.T) {
	r := NewRegistry()
	r.Register("custom_echo", func(ctx context.Context, args map[string]string) (string, error) {
		return "echo:" + args["msg"], nil
	})
	out, err := r.Execute(context.Background(), "custom_echo", map[string]string{"msg": "hello"}, time.Second)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out, "hello") {
		t.Errorf("output = %q, want contains 'hello'", out)
	}
}

func TestTimeout(t *testing.T) {
	r := NewRegistry()
	r.Register("slow", func(ctx context.Context, args map[string]string) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(10 * time.Second):
			return "done", nil
		}
	})
	_, err := r.Execute(context.Background(), "slow", nil, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}
