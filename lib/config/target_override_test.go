package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTargetOverrideConfig(t *testing.T) {
	const content = `[common]
server_addr=127.0.0.1:8024
conn_type=tcp
vkey=test

[ordinary]
# mode=udp_override
mode=tcp
server_port=10000
target_addr=127.0.0.1:9000

[domain]
host=example.test
target_addr=127.0.0.1:9001

[test_tcp_service]
# The server sends this hostname as Link.Host.
mode = tcp_override
match_addr = upstream-host.test:18080
target_addr = localhost:8080

[test_udp_service]
; Shared match address with TCP, independent target.
mode=udp_override
match_addr=upstream-host.test:18080
target_addr=[::1]:8081

[v6]
mode=tcp_override
match_addr=[::1]:18080
target_addr=8082

[port_only]
mode=tcp_override
match_addr=18080
target_addr=127.0.0.1:8083
`
	cfg, err := NewConfig(writeOverrideConfig(t, strings.ReplaceAll(content, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CommonConfig.Server != "127.0.0.1:8024" || cfg.CommonConfig.VKey != "test" || cfg.CommonConfig.Tp != "tcp" {
		t.Fatalf("common config parsed incorrectly: %+v", cfg.CommonConfig)
	}
	if len(cfg.Tasks) != 1 || cfg.Tasks[0].Remark != "ordinary" || cfg.Tasks[0].Mode != "tcp" || cfg.Tasks[0].Target.TargetStr != "127.0.0.1:9000" {
		t.Fatalf("want only the ordinary tunnel task, got %+v", cfg.Tasks)
	}
	if len(cfg.Hosts) != 1 || cfg.Hosts[0].Remark != "domain" || cfg.Hosts[0].Host != "example.test" {
		t.Fatalf("want only the domain proxy host, got %+v", cfg.Hosts)
	}
	for _, tc := range []struct{ network, host, target string }{
		{"tcp", "upstream-host.test:18080", "localhost:8080"},
		{"udp", "upstream-host.test:18080", "[::1]:8081"},
		{"tcp", "[::1]:18080", "8082"},
		{"tcp", "18080", "127.0.0.1:8083"},
		{"tcp", "127.0.0.1:18080", ""},
		{"tcp", "UPSTREAM-HOST.TEST:18080", ""},
		{"tcp", " upstream-host.test:18080", ""},
		{"udp", "18080", ""},
		{"http", "upstream-host.test:18080", ""},
		{"udp5", "upstream-host.test:18080", ""},
	} {
		if got, ok := cfg.TargetOverride(tc.network, tc.host); got != tc.target || ok != (tc.target != "") {
			t.Errorf("TargetOverride(%q, %q) = %q, %v; want %q", tc.network, tc.host, got, ok, tc.target)
		}
	}
}

func TestRejectInvalidTargetOverrideConfig(t *testing.T) {
	const prefix = "[common]\nserver_addr=127.0.0.1:8024\n[rule]\nmode=tcp_override\n"
	const valid = "match_addr=127.0.0.1:18080\ntarget_addr=8080\n"
	for _, tc := range []struct{ name, content, want string }{
		{"missing match", "target_addr=8080\n", "[rule]: match_addr is required"},
		{"missing target", "match_addr=18080\n", "[rule]: target_addr is required"},
		{"empty target", "match_addr=18080\ntarget_addr= \n", "[rule]: target_addr is required"},
		{"missing port", "match_addr=localhost\ntarget_addr=8080\n", "[rule]: invalid match_addr"},
		{"unbracketed IPv6", "match_addr=::1:80\ntarget_addr=8080\n", "[rule]: invalid match_addr"},
		{"invalid IPv4", "match_addr=127.0.0.999:80\ntarget_addr=8080\n", "[rule]: invalid match_addr"},
		{"invalid hostname", "match_addr=https://localhost:80\ntarget_addr=8080\n", "[rule]: invalid match_addr"},
		{"missing host", "match_addr=18080\ntarget_addr=:80\n", "[rule]: invalid target_addr"},
		{"zero port", "match_addr=18080\ntarget_addr=0\n", "[rule]: invalid target_addr"},
		{"port overflow", "match_addr=18080\ntarget_addr=65536\n", "[rule]: invalid target_addr"},
		{"list", "match_addr=18080\ntarget_addr=127.0.0.1:80,127.0.0.1:81\n", "[rule]: invalid target_addr"},
		{"duplicate field", valid + "target_addr=8081\n", "[rule]: duplicate target_addr"},
		{"duplicate rule", valid + "[second]\nmode=tcp_override\n" + valid, "[second]: duplicate tcp override"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := NewConfig(writeOverrideConfig(t, prefix+tc.content))
			if err == nil || !strings.Contains(err.Error(), tc.want) || cfg != nil {
				t.Fatalf("got config %v and error %v; want nil config and %q", cfg, err, tc.want)
			}
		})
	}
}

func writeOverrideConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "npc.conf")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
