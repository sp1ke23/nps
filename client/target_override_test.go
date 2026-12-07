package client

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/config"
	"ehang.io/nps/lib/conn"
)

const (
	backendTestTimeout = 3 * time.Second
	backendQuietTime   = 100 * time.Millisecond
	backendTestPayload = "ping"
)

func TestBackendOverrideForwarding(t *testing.T) {
	tcpOriginal := listenBackendTCP(t)
	udpOriginal := listenBackendUDP(t)
	tcpTarget := tcpTestBackend(t, "tcp override")
	udpTarget := udpTestBackend(t, "udp override")
	tcpHost, udpHost := tcpOriginal.Addr().String(), udpOriginal.LocalAddr().String()
	_, tcpPort, err := net.SplitHostPort(tcpHost)
	if err != nil {
		t.Fatal(err)
	}
	_, tcpTargetPort, err := net.SplitHostPort(tcpTarget)
	if err != nil {
		t.Fatal(err)
	}

	cfg := backendTestConfig(t, fmt.Sprintf(`[tcp]
mode=tcp_override
match_addr=%s
target_addr=%s
[udp]
mode=udp_override
match_addr=%s
target_addr=%s
[port]
mode=tcp_override
match_addr=%s
target_addr=%s
`, tcpHost, tcpTarget, udpHost, udpTarget, tcpPort, tcpTargetPort))
	client := NewRPClient("", "", "tcp", "", cfg, 0)

	t.Run("rejected stream", func(t *testing.T) {
		stream := openBackendTestLink(t, client, "http", tcpHost)
		assertBackendLinkClosed(t, stream, nil)
	})
	for _, tc := range []struct{ name, network, host, label string }{
		{"TCP hit after rejection", "tcp", tcpHost, "tcp override"},
		{"UDP hit", "udp", udpHost, "udp override"},
		{"port Host and target are supported", "tcp", tcpPort, "tcp override"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := openBackendTestLink(t, client, tc.network, tc.host)
			if _, err := io.WriteString(stream, backendTestPayload); err != nil {
				t.Fatal(err)
			}
			want := tc.label + ":" + backendTestPayload
			response := make([]byte, len(want))
			if _, err := io.ReadFull(stream, response); err != nil {
				t.Fatal(err)
			}
			if string(response) != want {
				t.Errorf("got %q; want %q", response, want)
			}
		})
	}
	assertNoBackendTCP(t, tcpOriginal)
	assertNoBackendUDP(t, udpOriginal)
}

func TestBackendOverrideRejectsUnlistedLinks(t *testing.T) {
	tcpBackend := listenBackendTCP(t)
	udpBackend := listenBackendUDP(t)
	tcpHost, udpHost := tcpBackend.Addr().String(), udpBackend.LocalAddr().String()
	_, tcpPort, err := net.SplitHostPort(tcpHost)
	if err != nil {
		t.Fatal(err)
	}
	_, udpPort, err := net.SplitHostPort(udpHost)
	if err != nil {
		t.Fatal(err)
	}
	cfg := backendTestConfig(t, fmt.Sprintf(`[tcp]
mode=tcp_override
match_addr=%s
target_addr=%s
[udp]
mode=udp_override
match_addr=%s
target_addr=%s
`, tcpHost, tcpHost, udpPort, udpHost))
	crossedCfg := backendTestConfig(t, fmt.Sprintf(`[tcp]
mode=tcp_override
match_addr=%s
target_addr=%s
[udp]
mode=udp_override
match_addr=%s
target_addr=%s
`, udpHost, udpHost, tcpHost, tcpHost))
	emptyCfg := backendTestConfig(t, "")

	for _, tc := range []struct {
		name, network, host string
		cfg                 *config.Config
	}{
		{"TCP port misses full address", "tcp", tcpPort, cfg},
		{"UDP full address misses port", "udp", udpHost, cfg},
		{"TCP rule does not allow UDP", "udp", udpHost, crossedCfg},
		{"UDP rule does not allow TCP", "tcp", tcpHost, crossedCfg},
		{"TCP empty rules", "tcp", tcpHost, emptyCfg},
		{"UDP empty rules", "udp", udpHost, emptyCfg},
		{"TCP no config", "tcp", tcpHost, nil},
		{"UDP no config", "udp", udpHost, nil},
		{"HTTP", "http", tcpHost, cfg},
		{"SOCKS5 UDP", "udp5", udpHost, cfg},
		{"TCP4", "tcp4", tcpHost, cfg},
		{"TCP6", "tcp6", tcpHost, cfg},
		{"UDP4", "udp4", udpHost, cfg},
		{"UDP6", "udp6", udpHost, cfg},
		{"unknown", "unknown", tcpHost, cfg},
		{"empty type", "", tcpHost, cfg},
		{"uppercase type", "TCP", tcpHost, cfg},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := NewRPClient("", "", "tcp", "", tc.cfg, 0)
			stream := openBackendTestLink(t, client, tc.network, tc.host)
			send := func() error {
				_, err := io.WriteString(stream, backendTestPayload)
				return err
			}
			if tc.network == "udp5" {
				header := common.NewUDPHeader(0, 0, common.ToSocksAddr(udpBackend.LocalAddr()))
				send = func() error {
					return common.NewUDPDatagram(header, []byte(backendTestPayload)).Write(stream)
				}
			}
			assertBackendLinkClosed(t, stream, send)
		})
	}
	assertNoBackendTCP(t, tcpBackend)
	assertNoBackendUDP(t, udpBackend)
}

func TestBackendOverrideDialErrorDoesNotFallBack(t *testing.T) {
	original := listenBackendTCP(t)
	unavailable := listenBackendTCP(t)
	target := unavailable.Addr().String()
	if err := unavailable.Close(); err != nil {
		t.Fatal(err)
	}
	cfg := backendTestConfig(t, fmt.Sprintf("[tcp]\nmode=tcp_override\nmatch_addr=%s\ntarget_addr=%s\n", original.Addr(), target))
	client := NewRPClient("", "", "tcp", "", cfg, 0)
	stream := openBackendTestLink(t, client, "tcp", original.Addr().String())
	assertBackendLinkClosed(t, stream, nil)
	assertNoBackendTCP(t, original)
}

func assertBackendLinkClosed(t *testing.T, stream net.Conn, send func() error) {
	t.Helper()
	if send != nil {
		if err := send(); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
	}
	if n, err := stream.Read(make([]byte, 32)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("got %d bytes and %v; want EOF after the stream is closed", n, err)
	}
}

func assertNoBackendTCP(t *testing.T, listener *net.TCPListener) {
	t.Helper()
	if err := listener.SetDeadline(time.Now().Add(backendQuietTime)); err != nil {
		t.Fatal(err)
	}
	backend, err := listener.Accept()
	if err == nil {
		backend.Close()
		t.Fatal("NPC dialed the original TCP backend")
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
}

func assertNoBackendUDP(t *testing.T, listener *net.UDPConn) {
	t.Helper()
	if err := listener.SetReadDeadline(time.Now().Add(backendQuietTime)); err != nil {
		t.Fatal(err)
	}
	n, address, err := listener.ReadFrom(make([]byte, 64))
	if err == nil {
		t.Fatalf("backend received an unexpected UDP datagram (%d bytes from %s)", n, address)
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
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

func openBackendTestLink(t *testing.T, client *TRPClient, network, host string) net.Conn {
	t.Helper()
	server, npc := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.handleChan(npc)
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

func listenBackendTCP(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	return listener
}

func tcpTestBackend(t *testing.T, label string) string {
	t.Helper()
	listener := listenBackendTCP(t)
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

func listenBackendUDP(t *testing.T) *net.UDPConn {
	t.Helper()
	backend, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { backend.Close() })
	return backend
}

func udpTestBackend(t *testing.T, label string) string {
	t.Helper()
	backend := listenBackendUDP(t)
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
