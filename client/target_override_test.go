package client

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/config"
	"ehang.io/nps/lib/conn"
)

const backendTestTimeout = 3 * time.Second
const backendTestPayload = "ping"

func TestBackendOverrideForwarding(t *testing.T) {
	tcpOriginal := tcpTestBackend(t, "tcp original")
	tcpTarget := tcpTestBackend(t, "tcp override")
	udpOriginal := udpTestBackend(t, "udp original")
	udpTarget := udpTestBackend(t, "udp override")
	_, tcpPort, err := net.SplitHostPort(tcpOriginal)
	if err != nil {
		t.Fatal(err)
	}
	_, tcpTargetPort, err := net.SplitHostPort(tcpTarget)
	if err != nil {
		t.Fatal(err)
	}
	tcpRule := fmt.Sprintf("[tcp]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", tcpOriginal, tcpTarget)
	udpRule := fmt.Sprintf("[udp]\nmode=udp_override\nmatch_addr=%s\ntarget_addr=%s\n", udpOriginal, udpTarget)
	cfg := backendTestConfig(t, tcpRule+udpRule)
	missCfg := backendTestConfig(t, fmt.Sprintf(`[tcp]
mode=tcp_override
match_addr=upstream.test:18080
target_addr=%s
[udp]
mode=udp_override
match_addr=upstream.test:18081
target_addr=%s
`, tcpTarget, udpTarget))
	portCfg := backendTestConfig(t, fmt.Sprintf("[port]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", tcpPort, tcpTargetPort))
	tcpOnlyForUDP := backendTestConfig(t, fmt.Sprintf("[tcp]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", udpOriginal, udpTarget))
	udpOnlyForTCP := backendTestConfig(t, fmt.Sprintf("[udp]\nmode=udp_override\nmatch_addr=%s\ntarget_addr=%s\n", tcpOriginal, tcpTarget))

	for _, tc := range []struct {
		name, network, host, want string
		cfg                       *config.Config
		fromServer                bool
	}{
		{"TCP hit", "tcp", tcpOriginal, "tcp override", cfg, true},
		{"UDP hit", "udp", udpOriginal, "udp override", cfg, true},
		{"TCP miss", "tcp", tcpOriginal, "tcp original", missCfg, true},
		{"UDP miss", "udp", udpOriginal, "udp original", missCfg, true},
		{"UDP skips TCP rule", "udp", udpOriginal, "udp original", tcpOnlyForUDP, true},
		{"TCP skips UDP rule", "tcp", tcpOriginal, "tcp original", udpOnlyForTCP, true},
		{"port Host misses expanded rule", "tcp", tcpPort, "tcp original", cfg, true},
		{"port Host hits literal rule", "tcp", tcpPort, "tcp override", portCfg, true},
		{"expanded Host misses port rule", "tcp", tcpOriginal, "tcp original", portCfg, true},
		{"P2P skips rule", "tcp", tcpOriginal, "tcp original", cfg, false},
		{"no config", "tcp", tcpOriginal, "tcp original", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := openBackendTestLink(t, tc.cfg, tc.network, tc.host, tc.fromServer)
			if _, err := io.WriteString(stream, backendTestPayload); err != nil {
				t.Fatal(err)
			}
			want := tc.want + ":" + backendTestPayload
			response := make([]byte, len(want))
			if _, err := io.ReadFull(stream, response); err != nil {
				t.Fatal(err)
			}
			if string(response) != want {
				t.Errorf("got %q; want %q", response, want)
			}
		})
	}
}

func TestBackendOverrideDialErrorDoesNotFallBack(t *testing.T) {
	original := tcpTestBackend(t, "original")
	unavailable, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := unavailable.Addr().String()
	if err := unavailable.Close(); err != nil {
		t.Fatal(err)
	}
	cfg := backendTestConfig(t, fmt.Sprintf("[tcp]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", original, target))
	stream := openBackendTestLink(t, cfg, "tcp", original, true)
	if _, err := io.WriteString(stream, backendTestPayload); err != nil && !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if n, err := stream.Read(make([]byte, 32)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("got %d bytes and %v; want EOF after override dial failed", n, err)
	}
}

func TestBackendOverrideSkipsHTTPAndSOCKS5UDP(t *testing.T) {
	t.Run("HTTP", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, r.URL.Path)
		}))
		defer backend.Close()
		original := strings.TrimPrefix(backend.URL, "http://")
		target := tcpTestBackend(t, "TCP override")
		cfg := backendTestConfig(t, fmt.Sprintf("[tcp]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", original, target))
		stream := openBackendTestLink(t, cfg, "http", original, true)
		if _, err := io.WriteString(stream, "GET /original HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(stream), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK || string(body) != "/original" {
			t.Fatalf("unexpected HTTP response: status %d, body %q, error %v", response.StatusCode, body, err)
		}
	})

	t.Run("SOCKS5 UDP", func(t *testing.T) {
		original := udpTestBackend(t, "original")
		target := udpTestBackend(t, "override")
		cfg := backendTestConfig(t, fmt.Sprintf("[udp]\nmode=udp_override\nmatch_addr=%s\ntarget_addr=%s\n", original, target))
		stream := openBackendTestLink(t, cfg, "udp5", original, true)
		address, err := net.ResolveUDPAddr("udp", original)
		if err != nil {
			t.Fatal(err)
		}
		header := common.NewUDPHeader(0, 0, common.ToSocksAddr(address))
		if err := common.NewUDPDatagram(header, []byte(backendTestPayload)).Write(stream); err != nil {
			t.Fatal(err)
		}
		framed := conn.NewConn(stream)
		length, err := framed.GetLen()
		if err != nil {
			t.Fatal(err)
		}
		datagram, err := framed.GetShortContent(length)
		if err != nil {
			t.Fatal(err)
		}
		reply, err := common.ReadUDPDatagram(bytes.NewReader(datagram))
		if err != nil {
			t.Fatal(err)
		}
		if string(reply.Data) != "original:"+backendTestPayload {
			t.Errorf("unexpected SOCKS5 UDP response: %q", reply.Data)
		}
	})
}

func backendTestConfig(t *testing.T, rules string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "npc.conf")
	if err := os.WriteFile(path, []byte("[common]\n"+rules), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func openBackendTestLink(t *testing.T, cfg *config.Config, network, host string, fromServer bool) net.Conn {
	t.Helper()
	server, npc := net.Pipe()
	done := make(chan struct{})
	client := NewRPClient("", "", "tcp", "", cfg, 0)
	go func() {
		defer close(done)
		client.handleChan(npc, fromServer)
	}()
	t.Cleanup(func() {
		server.Close()
		npc.Close()
		select {
		case <-done:
		case <-time.After(backendTestTimeout):
			t.Error("NPC channel handler did not stop")
		}
	})
	if err := server.SetDeadline(time.Now().Add(backendTestTimeout)); err != nil {
		t.Fatal(err)
	}
	link := conn.NewLink(network, host, false, false, "", false, "", conn.LinkTimeout(backendTestTimeout))
	if _, err := conn.NewConn(server).SendInfo(link, ""); err != nil {
		t.Fatal(err)
	}
	return server
}

func tcpTestBackend(t *testing.T, label string) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			backend, err := listener.Accept()
			if err != nil {
				return
			}
			backend.SetDeadline(time.Now().Add(backendTestTimeout))
			payload := make([]byte, len(backendTestPayload))
			if _, err := io.ReadFull(backend, payload); err == nil {
				fmt.Fprintf(backend, "%s:%s", label, payload)
			}
			backend.Close()
		}
	}()
	return listener.Addr().String()
}

func udpTestBackend(t *testing.T, label string) string {
	t.Helper()
	backend, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { backend.Close() })
	go func() {
		payload := make([]byte, 64)
		for {
			n, remote, err := backend.ReadFrom(payload)
			if err != nil {
				return
			}
			backend.WriteTo([]byte(label+":"+string(payload[:n])), remote)
		}
	}()
	return backend.LocalAddr().String()
}
