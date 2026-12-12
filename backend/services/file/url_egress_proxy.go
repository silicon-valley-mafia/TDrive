package file

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// urlEgressProxyMaxConns bounds the number of simultaneous upstream
// connections one external tool may open through the policy proxy.
const urlEgressProxyMaxConns = 32

// policyDialer returns the single dial function used by every URL import
// network path. It resolves the host, refuses the connection when any answer
// is not a public Internet address, and then dials one of the validated
// addresses so a second DNS answer cannot redirect the connection.
func (d *URLDownloader) policyDialer(connectTimeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
	resolver := d.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	return func(dialCtx context.Context, network, address string) (net.Conn, error) {
		host, port, splitErr := net.SplitHostPort(address)
		if splitErr != nil {
			return nil, splitErr
		}
		n, portErr := strconv.Atoi(port)
		if portErr != nil || n < 1 || n > 65535 {
			return nil, ErrURLDownloadBlocked
		}
		host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
		if host == "" || strings.ContainsAny(host, "\r\n\\/@") || numericLookingHost(host) {
			return nil, ErrURLDownloadBlocked
		}
		var ips []netip.Addr
		if literal, err := netip.ParseAddr(host); err == nil {
			ips = []netip.Addr{literal}
		} else {
			resolveCtx, resolveCancel := context.WithTimeout(dialCtx, connectTimeout)
			defer resolveCancel()
			answers, resolveErr := resolver.LookupNetIP(resolveCtx, "ip", host)
			if resolveErr != nil {
				return nil, resolveErr
			}
			ips = answers
		}
		if len(ips) == 0 {
			return nil, ErrURLDownloadBlocked
		}
		for _, ip := range ips {
			if !publicInternetIP(ip) {
				return nil, ErrURLDownloadBlocked
			}
		}
		dialer := net.Dialer{Timeout: connectTimeout, KeepAlive: -1}
		var last error
		for _, ip := range ips {
			target := net.JoinHostPort(ip.Unmap().String(), port)
			var conn net.Conn
			var dialErr error
			if d.dialOverride != nil {
				conn, dialErr = d.dialOverride(dialCtx, "tcp", target)
			} else {
				conn, dialErr = dialer.DialContext(dialCtx, "tcp", target)
			}
			if dialErr == nil {
				return conn, nil
			}
			last = dialErr
		}
		return nil, last
	}
}

// urlEgressProxy is a loopback-only HTTP proxy that external acquisition
// tools (yt-dlp, aria2c) are forced through. Every CONNECT tunnel and every
// forwarded request is dialled with the same public-address policy as the
// built-in Go downloader, including connections made after redirects, so an
// external tool cannot reach loopback, private, link-local or metadata
// addresses. The proxy requires a random per-instance credential so other
// local processes cannot use it as an open relay.
type urlEgressProxy struct {
	listener net.Listener
	server   *http.Server
	user     string
	password string
	dial     func(context.Context, string, string) (net.Conn, error)
	slots    chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	// blocked counts requests refused by the address policy, so callers can
	// tell a policy block apart from a site's own HTTP 403.
	blocked atomic.Int64
}

// policyBlocked reports whether the proxy refused at least one request
// because of the public-address policy.
func (p *urlEgressProxy) policyBlocked() bool { return p.blocked.Load() > 0 }

func randomHexToken(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

// startEgressProxy starts a proxy bound to 127.0.0.1 on a random port. The
// caller must Close it; Close also cancels every tunnel still open.
func (d *URLDownloader) startEgressProxy(parent context.Context) (*urlEgressProxy, error) {
	if parent == nil {
		parent = context.Background()
	}
	user, err := randomHexToken(8)
	if err != nil {
		return nil, err
	}
	password, err := randomHexToken(24)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	proxy := &urlEgressProxy{
		listener: listener,
		user:     "tdrive" + user,
		password: password,
		dial:     d.policyDialer(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout)),
		slots:    make(chan struct{}, urlEgressProxyMaxConns),
		ctx:      ctx,
		cancel:   cancel,
	}
	proxy.server = &http.Server{
		Handler:           proxy,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	proxy.wg.Add(1)
	go func() {
		defer proxy.wg.Done()
		_ = proxy.server.Serve(listener)
	}()
	return proxy, nil
}

// URL returns the proxy URL including its credential. It must only be given
// to child processes through private configuration files, never argv.
func (p *urlEgressProxy) URL() string {
	return (&url.URL{
		Scheme: "http",
		User:   url.UserPassword(p.user, p.password),
		Host:   p.listener.Addr().String(),
	}).String()
}

// Address returns host:port without credentials.
func (p *urlEgressProxy) Address() string { return p.listener.Addr().String() }

// Close stops the listener and every tunnel that is still open.
func (p *urlEgressProxy) Close() error {
	p.cancel()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := p.server.Shutdown(shutdownCtx); err != nil {
		_ = p.server.Close()
	}
	p.wg.Wait()
	return nil
}

func (p *urlEgressProxy) authorized(r *http.Request) bool {
	header := r.Header.Get("Proxy-Authorization")
	scheme, encoded, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Basic") {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return false
	}
	user, password, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return false
	}
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(p.user)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(p.password)) == 1
	return userOK && passOK
}

func (p *urlEgressProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		w.Header().Set("Proxy-Authenticate", `Basic realm="tdrive"`)
		http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
		return
	}
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodConnect {
		p.tunnel(w, r)
		return
	}
	p.forward(w, r)
}

func (p *urlEgressProxy) tunnel(w http.ResponseWriter, r *http.Request) {
	target := r.Host
	if _, _, err := net.SplitHostPort(target); err != nil {
		http.Error(w, "invalid CONNECT target", http.StatusBadRequest)
		return
	}
	dialCtx, cancel := context.WithTimeout(p.ctx, 2*urlDownloadConnectTimeout)
	upstream, err := p.dial(dialCtx, "tcp", target)
	cancel()
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, ErrURLDownloadBlocked) {
			status = http.StatusForbidden
			p.blocked.Add(1)
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "tunnel unsupported", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	stop := context.AfterFunc(p.ctx, func() {
		_ = client.Close()
		_ = upstream.Close()
	})
	defer stop()
	pipeConnections(client, buffered, upstream)
}

// urlEgressProxyIdleTimeout ends a tunnel direction that moves no data for
// this long, so a stalled peer cannot hold a proxy slot forever.
const urlEgressProxyIdleTimeout = 2 * time.Minute

// idleDeadlineConn refreshes read and write deadlines on every operation.
type idleDeadlineConn struct {
	net.Conn
	idle time.Duration
}

func (c idleDeadlineConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(c.idle))
	return c.Conn.Read(p)
}

func (c idleDeadlineConn) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(c.idle))
	return c.Conn.Write(p)
}

func pipeConnections(rawClient net.Conn, buffered *bufio.ReadWriter, rawUpstream net.Conn) {
	client := idleDeadlineConn{Conn: rawClient, idle: urlEgressProxyIdleTimeout}
	upstream := idleDeadlineConn{Conn: rawUpstream, idle: urlEgressProxyIdleTimeout}
	done := make(chan struct{}, 2)
	go func() {
		if buffered != nil && buffered.Reader.Buffered() > 0 {
			pending, _ := buffered.Reader.Peek(buffered.Reader.Buffered())
			_, _ = upstream.Write(pending)
		}
		_, _ = io.Copy(upstream, client)
		closeWrite(rawUpstream)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		closeWrite(rawClient)
		done <- struct{}{}
	}()
	<-done
	<-done
	_ = rawClient.Close()
	_ = rawUpstream.Close()
}

func closeWrite(conn net.Conn) {
	if tcp, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = tcp.CloseWrite()
		return
	}
	_ = conn.Close()
}

var hopByHopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// removeHopByHopHeaders drops the fixed hop-by-hop set and every header the
// Connection field names (RFC 9110 section 7.6.1).
func removeHopByHopHeaders(header http.Header) {
	for _, value := range header.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				header.Del(name)
			}
		}
	}
	for _, name := range hopByHopHeaders {
		header.Del(name)
	}
}

func (p *urlEgressProxy) forward(w http.ResponseWriter, r *http.Request) {
	if r.URL == nil || !r.URL.IsAbs() || r.URL.Scheme != "http" || r.URL.User != nil {
		http.Error(w, "only absolute http:// requests may be forwarded", http.StatusBadRequest)
		return
	}
	// The upstream request ends when either the client goes away or the
	// proxy closes, so an abandoned request cannot hold a slot.
	requestCtx, cancelRequest := context.WithCancel(r.Context())
	defer cancelRequest()
	stopOnClose := context.AfterFunc(p.ctx, cancelRequest)
	defer stopOnClose()
	outbound := r.Clone(requestCtx)
	outbound.RequestURI = ""
	removeHopByHopHeaders(outbound.Header)
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           p.dial,
		DisableKeepAlives:     true,
		DisableCompression:    true,
		ResponseHeaderTimeout: urlDownloadHeaderTimeout,
	}
	defer transport.CloseIdleConnections()
	response, err := transport.RoundTrip(outbound)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, ErrURLDownloadBlocked) {
			status = http.StatusForbidden
			p.blocked.Add(1)
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer response.Body.Close()
	removeHopByHopHeaders(response.Header)
	for key, values := range response.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}
