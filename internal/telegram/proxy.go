package telegram

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// ProxyOptions 代理配置，由用户自备并存 SQLite，不内置任何代理节点（AC-19~AC-22）。
// Type 取值：none（或空，自动读环境变量）、socks5、http。
type ProxyOptions struct {
	Type string
	Addr string
	User string
	Pass string
}

// proxyDialer 把 proxy.Dialer 适配成 dcs.DialFunc，并附上用于日志的元信息。
type proxyDialer struct {
	dialer proxy.Dialer
	mode   string // socks5 | http | direct
	addr   string // 不含凭据
	reason string // 应用内显式配置 | 环境变量 | 无代理配置，直连
}

func (d *proxyDialer) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := d.dialer.Dial(network, addr)
	if err != nil {
		slog.Error("telegram proxy dial failed", "mode", d.mode, "proxy_addr", sanitizeAddr(d.addr),
			"target", addr, "err", err)
		return nil, fmt.Errorf("代理拨号失败(%s): %w", d.mode, err)
	}
	return conn, nil
}

// buildProxyDialer 按「应用内显式配置 > 环境变量 > 直连」的优先级选择拨号器。
func buildProxyDialer(p ProxyOptions) (*proxyDialer, error) {
	switch strings.ToLower(strings.TrimSpace(p.Type)) {
	case "socks5":
		addr := strings.TrimSpace(p.Addr)
		if addr == "" {
			return nil, errors.New("SOCKS5 代理地址为空")
		}
		var auth *proxy.Auth
		if p.User != "" || p.Pass != "" {
			auth = &proxy.Auth{User: p.User, Password: p.Pass}
		}
		d, err := proxy.SOCKS5("tcp", addr, auth, proxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("创建 SOCKS5 拨号器: %w", err)
		}
		return &proxyDialer{dialer: d, mode: "socks5", addr: addr, reason: "应用内显式配置"}, nil
	case "http":
		addr := strings.TrimSpace(p.Addr)
		if addr == "" {
			return nil, errors.New("HTTP 代理地址为空")
		}
		d := &httpConnectDialer{addr: addr, user: p.User, pass: p.Pass, forward: proxy.Direct}
		return &proxyDialer{dialer: d, mode: "http", addr: addr, reason: "应用内显式配置"}, nil
	case "none", "":
		if d, mode, addr, ok := envProxyDialer(); ok {
			return &proxyDialer{dialer: d, mode: mode, addr: addr, reason: "环境变量"}, nil
		}
		return &proxyDialer{dialer: proxy.Direct, mode: "direct", reason: "无代理配置，直连"}, nil
	default:
		return nil, fmt.Errorf("未知代理类型 %q（仅支持 none/socks5/http）", p.Type)
	}
}

// envProxyDialer 读取 ALL_PROXY / HTTPS_PROXY / SOCKS5_PROXY 与 NO_PROXY。
// 与 x/net/proxy.FromEnvironment 只认 ALL_PROXY 不同，这里覆盖文档 007 要求的全部变量。
func envProxyDialer() (proxy.Dialer, string, string, bool) {
	raw := firstEnv("ALL_PROXY", "all_proxy", "HTTPS_PROXY", "https_proxy", "SOCKS5_PROXY", "socks5_proxy")
	if raw == "" {
		return nil, "", "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		slog.Warn("telegram invalid env proxy url", "err", err)
		return nil, "", "", false
	}

	var d proxy.Dialer
	var mode, addr string
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		port := u.Port()
		if port == "" {
			port = "1080"
		}
		addr = net.JoinHostPort(u.Hostname(), port)
		var auth *proxy.Auth
		if u.User != nil {
			auth = &proxy.Auth{User: u.User.Username()}
			if pw, ok := u.User.Password(); ok {
				auth.Password = pw
			}
		}
		d, err = proxy.SOCKS5("tcp", addr, auth, proxy.Direct)
		mode = "socks5"
	case "http", "https":
		port := u.Port()
		if port == "" {
			if strings.EqualFold(u.Scheme, "https") {
				port = "443"
			} else {
				port = "80"
			}
		}
		addr = net.JoinHostPort(u.Hostname(), port)
		var user, pass string
		if u.User != nil {
			user = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				pass = pw
			}
		}
		d = &httpConnectDialer{addr: addr, user: user, pass: pass, forward: proxy.Direct}
		mode = "http"
	default:
		slog.Warn("telegram unsupported env proxy scheme", "scheme", u.Scheme)
		return nil, "", "", false
	}
	if err != nil {
		slog.Error("telegram env proxy dialer failed", "scheme", u.Scheme, "err", err)
		return nil, "", "", false
	}
	if noProxy := firstEnv("NO_PROXY", "no_proxy"); noProxy != "" {
		perHost := proxy.NewPerHost(d, proxy.Direct)
		perHost.AddFromString(noProxy)
		d = perHost
	}
	return d, mode, addr, true
}

func firstEnv(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// sanitizeAddr 去掉可能随地址传入的 userinfo，避免地址里的凭据进入日志。
func sanitizeAddr(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return addr
}

// httpConnectDialer 通过 HTTP CONNECT 建立隧道。x/net/proxy 不支持 HTTP 代理，故自行实现。
type httpConnectDialer struct {
	addr    string
	user    string
	pass    string
	forward proxy.Dialer
}

func (d *httpConnectDialer) Dial(network, addr string) (net.Conn, error) {
	forward := d.forward
	if forward == nil {
		forward = proxy.Direct
	}
	conn, err := forward.Dial("tcp", d.addr)
	if err != nil {
		return nil, fmt.Errorf("连接 HTTP 代理 %s: %w", sanitizeAddr(d.addr), err)
	}
	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: addr},
		Host:   addr,
		Header: make(http.Header),
	}
	if d.user != "" || d.pass != "" {
		req.Header.Set("Proxy-Authorization", "Basic "+
			base64.StdEncoding.EncodeToString([]byte(d.user+":"+d.pass)))
	}
	if err := req.Write(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("发送 CONNECT 请求: %w", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("读取 CONNECT 响应: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		_ = conn.Close()
		return nil, fmt.Errorf("HTTP 代理 CONNECT 失败: status=%s", resp.Status)
	}
	return &bufferedConn{Conn: conn, r: br}, nil
}

// bufferedConn 保证 http.ReadResponse 预读的字节不会丢失。
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// TestTarget 是「测试连接」的默认目标：Telegram 服务器入口（015 AC-52）。
const TestTarget = "api.telegram.org:443"

// TestThroughProxy 用给定代理配置向 target 发起 TCP + TLS 握手，
// 模拟「经该代理连接 Telegram 服务器」。返回握手延迟与归纳后的失败
// 原因档次（timeout / refused / auth / handshake / other）；reason 不含
// 地址原文、凭据或服务器原始报文，可安全回填到视图状态。
func TestThroughProxy(p ProxyOptions, target string, timeout time.Duration) (time.Duration, string, error) {
	if target == "" {
		target = TestTarget
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	start := time.Now()
	dialer, err := buildProxyDialer(p)
	if err != nil {
		return 0, "other", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := dialer.Dial(ctx, "tcp", target)
	if err != nil {
		return 0, classifyDialErr(err), err
	}
	host, _, splitErr := net.SplitHostPort(target)
	if splitErr != nil {
		host = target
	}
	tlsConn := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return 0, classifyHandshakeErr(err), err
	}
	_ = tlsConn.Close()
	return time.Since(start), "", nil
}

// classifyDialErr 把拨号错误归纳成档次，不携带凭据。
func classifyDialErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return "timeout"
	}
	msg := err.Error()
	if strings.Contains(msg, "refused") {
		return "refused"
	}
	if strings.Contains(msg, "auth") || strings.Contains(msg, "认证") {
		return "auth"
	}
	return "other"
}

func classifyHandshakeErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return "timeout"
	}
	return "handshake"
}

func isTimeout(err error) bool {
	var ne net.Error
	if errors.As(err, &ne) {
		return ne.Timeout()
	}
	return false
}
