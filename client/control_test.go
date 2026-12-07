package client

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/conn"
)

func TestGetNextAddr(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"1.2.3.4:8029", 1, "1.2.3.4:8030"},
		{"1.2.3.4:8029", 2, "1.2.3.4:8031"},
		{"[::1]:8029", 1, "[::1]:8030"},
	}
	for _, c := range cases {
		got, err := getNextAddr(c.in, c.n)
		if err != nil {
			t.Fatalf("getNextAddr(%q, %d) error: %v", c.in, c.n, err)
		}
		if got != c.want {
			t.Fatalf("getNextAddr(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}

	for _, invalid := range []string{"1.2.3.4", "1.2.3.4:", "1.2.3.4:x", "a:b:c"} {
		if _, err := getNextAddr(invalid, 1); err == nil {
			t.Fatalf("getNextAddr(%q) should fail", invalid)
		}
	}
}

func TestGetAddrInterval(t *testing.T) {
	if v, err := getAddrInterval("1.2.3.4:8029", "1.2.3.4:8030", "1.2.3.4:8031"); err != nil || v != 1 {
		t.Fatalf("unexpected interval %d, err %v", v, err)
	}
	if v, err := getAddrInterval("1.2.3.4:8031", "1.2.3.4:8030", "1.2.3.4:8029"); err != nil || v != -1 {
		t.Fatalf("unexpected interval %d, err %v", v, err)
	}
	if v, err := getAddrInterval("[::1]:8029", "[::1]:8030", "[::1]:8031"); err != nil || v != 1 {
		t.Fatalf("unexpected interval %d, err %v", v, err)
	}
}

// 覆盖 #126：服务端未配置 p2p_ip / p2p_port 时会返回空地址或 ":0"，
// 客户端应给出明确错误而不是 strconv.Atoi 之类的内部错误。
func TestHandleP2PUdpRejectsInvalidServerAddr(t *testing.T) {
	for _, addr := range []string{"", ":0", "1.2.3.4:", "0.0.0.0:"} {
		if _, _, err := handleP2PUdp("127.0.0.1:0", addr, "pwd", common.WORK_P2P_VISITOR); err == nil {
			t.Fatalf("expected an error for p2p server address %q", addr)
		}
	}
}

func TestHandleMainRejectsServerInitiatedP2P(t *testing.T) {
	backend := listenBackendUDP(t)
	server, _ := openTestControlStream(t)
	if _, err := io.WriteString(server, common.NEW_UDP_CONN); err != nil {
		t.Fatal(err)
	}
	if err := server.WriteLenContent([]byte(backend.LocalAddr().String())); err != nil {
		t.Fatal(err)
	}
	if err := server.WriteLenContent([]byte("test-password")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(server, common.REPORT_LOCAL_IP); err != nil {
		t.Fatal(err)
	}
	reply, err := server.GetShortLenContent()
	if err != nil || string(reply) != "192.0.2.1" {
		t.Fatalf("next control message returned %q, %v", reply, err)
	}
	assertNoBackendUDP(t, backend)
}

func TestHandleMainClosesOnTruncatedP2PRequest(t *testing.T) {
	for _, field := range []string{"address", "password"} {
		t.Run(field, func(t *testing.T) {
			server, client := openTestControlStream(t)
			if _, err := io.WriteString(server, common.NEW_UDP_CONN); err != nil {
				t.Fatal(err)
			}
			if field == "password" {
				if err := server.WriteLenContent([]byte("127.0.0.1:8080")); err != nil {
					t.Fatal(err)
				}
			}
			if err := binary.Write(server, binary.LittleEndian, int32(4)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(server, "x"); err != nil {
				t.Fatal(err)
			}
			server.Close()
			select {
			case <-client.closeCh:
			case <-time.After(backendTestTimeout):
				t.Fatal("NPC left the truncated control stream open")
			}
		})
	}
}

// Give REPORT_LOCAL_IP a local endpoint without looking up the test host's interfaces.
type testControlConn struct{ net.Conn }

func (testControlConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1)}
}

func openTestControlStream(t *testing.T) (*conn.Conn, *TRPClient) {
	t.Helper()
	server, npc := net.Pipe()
	client := NewRPClient("", "", "tcp", "", nil, 0)
	client.signal = conn.NewConn(testControlConn{npc})
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.handleMain()
	}()
	t.Cleanup(func() {
		server.Close()
		npc.Close()
		select {
		case <-done:
		case <-time.After(backendTestTimeout):
			t.Error("NPC control handler did not stop")
		}
	})
	if err := server.SetDeadline(time.Now().Add(backendTestTimeout)); err != nil {
		t.Fatal(err)
	}
	return conn.NewConn(server), client
}
