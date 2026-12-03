package telegram

import (
	"bufio"
	"bytes"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
)

func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"ALL_PROXY", "all_proxy", "HTTPS_PROXY", "https_proxy",
		"SOCKS5_PROXY", "socks5_proxy", "NO_PROXY", "no_proxy",
	} {
		t.Setenv(name, "")
	}
}

func TestBuildProxyDialer_Explicit(t *testing.T) {
	clearProxyEnv(t)

	cases := []struct {
		name   string
		opts   ProxyOptions
		mode   string
		addr   string
		reason string
	}{
		{"socks5", ProxyOptions{Type: "socks5", Addr: "127.0.0.1:1080", User: "u", Pass: "p"},
			"socks5", "127.0.0.1:1080", "应用内显式配置"},
		{"http", ProxyOptions{Type: "http", Addr: "127.0.0.1:8080", User: "u", Pass: "p"},
			"http", "127.0.0.1:8080", "应用内显式配置"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := buildProxyDialer(tc.opts)
			if err != nil {
				t.Fatalf("buildProxyDialer: %v", err)
			}
			if d.mode != tc.mode || d.addr != tc.addr || d.reason != tc.reason {
				t.Fatalf("got mode=%q addr=%q reason=%q", d.mode, d.addr, d.reason)
			}
		})
	}
}

func TestBuildProxyDialer_Direct(t *testing.T) {
	clearProxyEnv(t)
	d, err := buildProxyDialer(ProxyOptions{Type: "none"})
	if err != nil {
		t.Fatalf("buildProxyDialer: %v", err)
	}
	if d.mode != "direct" || d.reason != "无代理配置，直连" {
		t.Fatalf("got mode=%q reason=%q", d.mode, d.reason)
	}
}

func TestBuildProxyDialer_Environment(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	d, err := buildProxyDialer(ProxyOptions{})
	if err != nil {
		t.Fatalf("buildProxyDialer: %v", err)
	}
	if d.mode != "socks5" || d.addr != "127.0.0.1:1080" || d.reason != "环境变量" {
		t.Fatalf("got mode=%q addr=%q reason=%q", d.mode, d.addr, d.reason)
	}

	clearProxyEnv(t)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8080")
	d, err = buildProxyDialer(ProxyOptions{Type: "none"})
	if err != nil {
		t.Fatalf("buildProxyDialer: %v", err)
	}
	if d.mode != "http" || d.addr != "127.0.0.1:8080" || d.reason != "环境变量" {
		t.Fatalf("got mode=%q addr=%q reason=%q", d.mode, d.addr, d.reason)
	}
}

func TestBuildProxyDialer_ExplicitOverridesEnv(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	d, err := buildProxyDialer(ProxyOptions{Type: "http", Addr: "127.0.0.1:8080"})
	if err != nil {
		t.Fatalf("buildProxyDialer: %v", err)
	}
	if d.mode != "http" || d.reason != "应用内显式配置" {
		t.Fatalf("got mode=%q reason=%q", d.mode, d.reason)
	}
}

func TestBuildProxyDialer_Invalid(t *testing.T) {
	clearProxyEnv(t)
	if _, err := buildProxyDialer(ProxyOptions{Type: "https"}); err == nil {
		t.Fatal("未知类型应报错")
	}
	if _, err := buildProxyDialer(ProxyOptions{Type: "socks5"}); err == nil {
		t.Fatal("缺少地址应报错")
	}
	if _, err := buildProxyDialer(ProxyOptions{Type: "http"}); err == nil {
		t.Fatal("缺少地址应报错")
	}
}

func TestHTTPConnectDialer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		var header strings.Builder
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			header.WriteString(line)
			if line == "\r\n" || line == "\n" {
				break
			}
		}
		got <- header.String()
		if _, err := conn.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n")); err != nil {
			return
		}
		_, _ = io.Copy(conn, conn)
	}()

	d := &httpConnectDialer{addr: ln.Addr().String(), user: "alice", pass: "s3cret"}
	conn, err := d.Dial("tcp", "example.com:443")
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	header := <-got
	if !strings.Contains(header, "CONNECT example.com:443 HTTP/1.1") {
		t.Errorf("CONNECT 请求行不正确: %q", header)
	}
	if !strings.Contains(header, "Proxy-Authorization: Basic YWxpY2U6czNjcmV0") {
		t.Errorf("Basic Auth 头不正确: %q", header)
	}

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("读取隧道数据: %v", err)
	}
	if string(buf) != "ping" {
		t.Errorf("隧道数据不一致: %q", buf)
	}
}

func TestProxyPasswordNotLogged(t *testing.T) {
	clearProxyEnv(t)
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(old)

	_, err := buildProxyDialer(ProxyOptions{
		Type: "socks5", Addr: "127.0.0.1:1080", User: "alice", Pass: "s3cret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "s3cret") || strings.Contains(out.String(), "alice") {
		t.Errorf("代理凭据不应写入日志: %q", out.String())
	}
}

func TestMaskPhoneAndSanitizeAddr(t *testing.T) {
	if got := maskPhone("+8613800001234"); got != "+86 **** 1234" {
		t.Errorf("maskPhone: %q", got)
	}
	if got := sanitizeAddr("user:pass@127.0.0.1:1080"); got != "127.0.0.1:1080" {
		t.Errorf("sanitizeAddr: %q", got)
	}
}
