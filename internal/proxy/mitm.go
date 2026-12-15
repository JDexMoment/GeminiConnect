package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

const (
	proxyIdleTimeout         = 60 * time.Second
	mitmKeepAliveTimeout     = 120 * time.Second
	relayIdleTimeout         = 10 * time.Minute
	dialAttemptDelay         = 150 * time.Millisecond
	upstreamHandshakeTimeout = 15 * time.Second
	upstreamHeaderTimeout    = 60 * time.Second
)

var errKillSwitch = errors.New("vpn reconnecting (kill-switch active)")

func (s *Server) notifySuccess(gen uint64) {
	if s.opts.VPNNotifier == nil {
		return
	}
	if gn, ok := s.opts.VPNNotifier.(GenVPNNotifier); ok {
		gn.NoteSuccessGen(gen)
		return
	}
	s.opts.VPNNotifier.NoteSuccess()
}

func (s *Server) notifyFailure(gen uint64, reason string) {
	if s.opts.VPNNotifier == nil {
		return
	}
	if gn, ok := s.opts.VPNNotifier.(GenVPNNotifier); ok {
		gn.NoteFailureGen(gen, reason)
		return
	}
	s.opts.VPNNotifier.NoteFailure(reason)
}

func (s *Server) notifyBlocked(gen uint64, reason string) {
	if s.opts.VPNNotifier == nil {
		return
	}
	if gn, ok := s.opts.VPNNotifier.(GenVPNNotifier); ok {
		gn.NoteBlockedGen(gen, reason)
		return
	}
	s.opts.VPNNotifier.NoteBlocked(reason)
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) {
	return b.r.Read(p)
}

func (s *Server) handleClientConn(ctx context.Context, conn net.Conn) {
	s.trackConn(conn, true)
	defer s.trackConn(conn, false)
	defer conn.Close()

	br := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(proxyIdleTimeout))
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	if req.Method == http.MethodConnect {
		s.handleConnect(ctx, conn, br, req)
		return
	}

	if strings.HasPrefix(req.URL.Path, "/_agy_") && req.URL.Host == "" {
		_ = req.Body.Close()
		handleControlConn(conn, req, s.token, s.opts.ControlHandler, s.traffic != nil, s.dirTag)
		return
	}

	s.handlePlainHTTP(ctx, conn, req)
}

func (s *Server) handleOverflowConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	if strings.HasPrefix(req.URL.Path, "/_agy_") && req.URL.Host == "" {
		_ = req.Body.Close()
		handleControlConn(conn, req, s.token, s.opts.ControlHandler, s.traffic != nil, s.dirTag)
		return
	}
	_ = req.Body.Close()
	writeSimpleResponse(conn, http.StatusServiceUnavailable, nil, []byte("proxy busy"))
}

func (s *Server) handleConnect(ctx context.Context, clientConn net.Conn, br *bufio.Reader, req *http.Request) {
	_ = req.Body.Close()

	host, port, err := parseConnectTarget(req.Host)
	if err != nil {
		writeSimpleResponse(clientConn, http.StatusBadRequest, nil, []byte("invalid CONNECT target"))
		return
	}

	if netutil.IsSelfProxy(host, port, s.Port()) {
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("self-loop rejected"))
		return
	}

	if (port == 443 || s.opts.InterceptAnyPort) && s.isInterceptedHost(host) {
		s.handleMITMConnect(ctx, clientConn, br, host, port)
		return
	}

	start := time.Now()
	upConn, gen, err := s.dialUpstreamWithRetry(ctx, host, port)
	if err != nil {
		if errors.Is(err, errKillSwitch) {
			config.DefaultLogger().Log("WARN", "route", "kill-switch blocked connect host=%s port=%d", host, port)
			s.recordConnectTraffic(host, port, http.StatusServiceUnavailable, start, err)
			writeSimpleResponse(clientConn, http.StatusServiceUnavailable, nil, []byte(errKillSwitch.Error()))
			return
		}
		if !isPrivateOrLocalHost(host) && (strings.Contains(err.Error(), "dial proxy") || s.isInterceptedHost(host) || isGoogleOrCloudCodeHost(host)) {
			config.DefaultLogger().Log("ERROR", "route", "upstream dial failed host=%s port=%d gen=%d err=%q", host, port, gen, err.Error())
			s.notifyFailure(gen, err.Error())
		}
		s.recordConnectTraffic(host, port, http.StatusBadGateway, start, err)
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("upstream dial failed"))
		return
	}
	defer upConn.Close()

	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	s.recordConnectTraffic(host, port, http.StatusOK, start, nil)
	if !isPrivateOrLocalHost(host) {
		s.notifySuccess(gen)
	}

	var src net.Conn
	if br.Buffered() > 0 {
		src = &bufferedConn{Conn: clientConn, r: br}
	} else {
		src = clientConn
	}
	relayBidirectional(ctx, src, upConn)
}

func (s *Server) handleMITMConnect(ctx context.Context, clientConn net.Conn, br *bufio.Reader, host string, port int) {
	tlsCfg, err := s.ca.LeafTLSConfig(host)
	if err != nil {
		writeSimpleResponse(clientConn, http.StatusInternalServerError, nil, []byte("leaf cert error"))
		return
	}

	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	rawClient := clientConn
	if br.Buffered() > 0 {
		rawClient = &bufferedConn{Conn: clientConn, r: br}
	}

	tlsClient := tls.Server(rawClient, tlsCfg)
	hsCtx, hsCancel := context.WithTimeout(ctx, 15*time.Second)
	err = tlsClient.HandshakeContext(hsCtx)
	hsCancel()
	if err != nil {
		return
	}
	defer tlsClient.Close()

	s.serveMITMSession(ctx, tlsClient, host, port)
}

func (s *Server) serveMITMSession(ctx context.Context, clientTLS *tls.Conn, host string, port int) {
	br := bufio.NewReader(clientTLS)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = clientTLS.SetReadDeadline(time.Now().Add(mitmKeepAliveTimeout))
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		_ = clientTLS.SetReadDeadline(time.Time{})

		if ShouldRewriteForHosts(host, req.URL.Path, s.interceptHosts) {
			if !s.handleRewrittenRequest(ctx, clientTLS, req, host, port) {
				return
			}
			continue
		}

		keepAlive := s.forwardMITMStream(ctx, clientTLS, req, host, port)
		if !keepAlive {
			return
		}
	}
}

func (s *Server) handleRewrittenRequest(ctx context.Context, clientTLS *tls.Conn, req *http.Request, host string, port int) bool {
	start := time.Now()
	if strings.EqualFold(req.Header.Get("Expect"), "100-continue") {
		_, _ = io.WriteString(clientTLS, "HTTP/1.1 100 Continue\r\n\r\n")
		req.Header.Del("Expect")
	}

	reqBody, err := readCappedBody(req.Body, MaxRewriteBody)
	_ = req.Body.Close()
	if err != nil {
		if errors.Is(err, ErrBodyTooLarge) {
			s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusRequestEntityTooLarge, start, req.Header, nil, nil, nil, true, false, err)
			writeSimpleResponse(clientTLS, http.StatusRequestEntityTooLarge, nil, []byte("request body too large"))
			return false
		}
		s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusBadRequest, start, req.Header, nil, nil, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadRequest, nil, []byte("read request body failed"))
		return false
	}

	upTLS, gen, err := s.dialUpstreamTLS(ctx, host, port)
	if err != nil {
		if errors.Is(err, errKillSwitch) {
			config.DefaultLogger().Log("WARN", "antigravity", "kill-switch blocked MITM request host=%s path=%s", host, req.URL.Path)
			s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusServiceUnavailable, start, req.Header, nil, reqBody, nil, false, false, err)
			writeSimpleResponse(clientTLS, http.StatusServiceUnavailable, nil, []byte(errKillSwitch.Error()))
			return false
		}
		config.DefaultLogger().Log("ERROR", "antigravity", "MITM upstream TLS failed host=%s path=%s gen=%d err=%q", host, req.URL.Path, gen, err.Error())
		s.notifyFailure(gen, err.Error())
		s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusBadGateway, start, req.Header, nil, reqBody, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream TLS failed"))
		return false
	}
	config.DefaultLogger().Log("INFO", "antigravity", "rewriting loadCodeAssist host=%s path=%s", host, req.URL.Path)
	defer upTLS.Close()

	outReq := req.Clone(ctx)
	outReq.URL.Scheme = "https"
	outReq.URL.Host = net.JoinHostPort(host, strconv.Itoa(port))
	outReq.RequestURI = ""
	outReq.Body = io.NopCloser(bytes.NewReader(reqBody))
	outReq.ContentLength = int64(len(reqBody))
	outReq.TransferEncoding = nil
	outReq.Header.Del("Transfer-Encoding")
	outReq.Header.Set("Accept-Encoding", "gzip, deflate")
	outReq.Header.Set("Connection", "close")

	if err := outReq.Write(upTLS); err != nil {
		s.notifyFailure(gen, err.Error())
		s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusBadGateway, start, req.Header, nil, reqBody, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream write failed"))
		return false
	}

	upReader := bufio.NewReader(upTLS)
	_ = upTLS.SetReadDeadline(time.Now().Add(upstreamHeaderTimeout))
	resp, err := http.ReadResponse(upReader, outReq)
	_ = upTLS.SetReadDeadline(time.Time{})
	if err != nil {
		s.notifyFailure(gen, err.Error())
		s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusBadGateway, start, req.Header, nil, reqBody, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream read failed"))
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		s.notifyBlocked(gen, "upstream 403")
	} else if resp.StatusCode < 500 {
		s.notifySuccess(gen)
	}

	aeLower := strings.ToLower(req.Header.Get("Accept-Encoding"))
	acceptsGzip := strings.Contains(aeLower, "gzip")
	acceptsDeflate := strings.Contains(aeLower, "deflate")
	outBody, outHdr, err := RewriteResponse(resp, req.Method, acceptsGzip, acceptsDeflate)
	if err != nil {
		s.recordMITMTraffic("mitm_rewrite", req, host, port, http.StatusBadGateway, start, req.Header, resp.Header, reqBody, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("rewrite failed"))
		return false
	}
	clientWantsKeepAlive := !req.Close && !strings.EqualFold(req.Header.Get("Connection"), "close")
	if clientWantsKeepAlive {
		if outHdr == nil {
			outHdr = make(http.Header)
		}
		outHdr.Set("Connection", "keep-alive")
	}
	writeSimpleResponse(clientTLS, resp.StatusCode, outHdr, outBody)
	s.recordMITMTraffic("mitm_rewrite", req, host, port, resp.StatusCode, start, req.Header, outHdr, reqBody, outBody, false, false, nil)
	return clientWantsKeepAlive
}

func (s *Server) forwardMITMStream(ctx context.Context, clientTLS *tls.Conn, req *http.Request, host string, port int) bool {
	start := time.Now()
	defer req.Body.Close()
	if strings.EqualFold(req.Header.Get("Expect"), "100-continue") {
		_, _ = io.WriteString(clientTLS, "HTTP/1.1 100 Continue\r\n\r\n")
		req.Header.Del("Expect")
	}

	upTLS, gen, err := s.dialUpstreamTLS(ctx, host, port)
	if err != nil {
		if errors.Is(err, errKillSwitch) {
			config.DefaultLogger().Log("WARN", "antigravity", "kill-switch blocked MITM request host=%s path=%s", host, req.URL.Path)
			s.recordMITMTraffic("mitm_stream", req, host, port, http.StatusServiceUnavailable, start, req.Header, nil, nil, nil, false, false, err)
			writeSimpleResponse(clientTLS, http.StatusServiceUnavailable, nil, []byte(errKillSwitch.Error()))
			return false
		}
		config.DefaultLogger().Log("ERROR", "antigravity", "MITM upstream TLS failed host=%s path=%s gen=%d err=%q", host, req.URL.Path, gen, err.Error())
		s.notifyFailure(gen, err.Error())
		s.recordMITMTraffic("mitm_stream", req, host, port, http.StatusBadGateway, start, req.Header, nil, nil, nil, false, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream TLS failed"))
		return false
	}
	defer upTLS.Close()

	isUpgrade := strings.EqualFold(req.Header.Get("Upgrade"), "websocket") ||
		strings.Contains(strings.ToLower(req.Header.Get("Connection")), "upgrade")

	outReq := req.Clone(ctx)
	outReq.URL.Scheme = "https"
	outReq.URL.Host = net.JoinHostPort(host, strconv.Itoa(port))
	outReq.RequestURI = ""
	if !isUpgrade {
		outReq.Header.Set("Connection", "close")
	}
	captureOn := s.traffic.Enabled() && !isUpgrade
	var reqCap, respCap *limitedCaptureBuffer
	if captureOn && outReq.Body != nil && outReq.Body != http.NoBody {
		reqCap = &limitedCaptureBuffer{limit: maxCaptureBodyBytes + 1}
		outReq.Body = &captureReadCloser{r: io.TeeReader(outReq.Body, reqCap), c: outReq.Body}
	}
	if err := outReq.Write(upTLS); err != nil {
		config.DefaultLogger().Log("ERROR", "route", "MITM stream write failed host=%s path=%s err=%q", host, req.URL.Path, err.Error())
		s.notifyFailure(gen, err.Error())
		reqBytes, reqCapTrunc := readCaptureBytes(reqCap)
		s.recordMITMTraffic("mitm_stream", req, host, port, http.StatusBadGateway, start, req.Header, nil, reqBytes, nil, reqCapTrunc, false, err)
		writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream write failed"))
		return false
	}

	upReader := bufio.NewReader(upTLS)
	var resp *http.Response
	_ = upTLS.SetReadDeadline(time.Now().Add(upstreamHeaderTimeout))
	for {
		resp, err = http.ReadResponse(upReader, outReq)
		if err != nil {
			_ = upTLS.SetReadDeadline(time.Time{})
			config.DefaultLogger().Log("ERROR", "route", "MITM stream read failed host=%s path=%s err=%q", host, req.URL.Path, err.Error())
			s.notifyFailure(gen, err.Error())
			reqBytes, reqCapTrunc := readCaptureBytes(reqCap)
			s.recordMITMTraffic("mitm_stream", req, host, port, http.StatusBadGateway, start, req.Header, nil, reqBytes, nil, reqCapTrunc, false, err)
			writeSimpleResponse(clientTLS, http.StatusBadGateway, nil, []byte("upstream read failed"))
			return false
		}
		if resp.StatusCode >= 100 && resp.StatusCode < 200 && resp.StatusCode != http.StatusSwitchingProtocols {
			_ = resp.Body.Close()
			continue
		}
		break
	}
	_ = upTLS.SetReadDeadline(time.Time{})
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusSwitchingProtocols {
		s.notifySuccess(gen)
		s.recordMITMTraffic("mitm_stream", req, host, port, resp.StatusCode, start, req.Header, resp.Header, nil, nil, false, false, nil)
		if err := resp.Write(clientTLS); err != nil {
			return false
		}
		var upSrc net.Conn = upTLS
		if upReader.Buffered() > 0 {
			upSrc = &bufferedConn{Conn: upTLS, r: upReader}
		}
		relayBidirectional(ctx, clientTLS, upSrc)
		return false
	}

	if resp.StatusCode == http.StatusForbidden {
		s.notifyBlocked(gen, "upstream 403")
	} else if resp.StatusCode < 500 {
		s.notifySuccess(gen)
	}

	var captureWriter io.Writer
	if captureOn {
		respCap = &limitedCaptureBuffer{limit: maxCaptureBodyBytes + 1}
		captureWriter = respCap
	}
	clientWantsKeepAlive := !req.Close && !strings.EqualFold(req.Header.Get("Connection"), "close") && resp.ContentLength >= 0
	streamErr := writeStreamingResponse(clientTLS, resp, clientWantsKeepAlive, captureWriter)
	if streamErr != nil {
		config.DefaultLogger().Log("WARN", "route", "MITM stream interrupted host=%s path=%s err=%q", host, req.URL.Path, streamErr.Error())
		s.notifyFailure(gen, streamErr.Error())
	}
	if captureOn {
		reqBytes, reqCapTrunc := readCaptureBytes(reqCap)
		respBytes, respCapTrunc := readCaptureBytes(respCap)
		s.recordMITMTraffic("mitm_stream", req, host, port, resp.StatusCode, start, req.Header, resp.Header, reqBytes, respBytes, reqCapTrunc, respCapTrunc, streamErr)
	}
	if streamErr != nil {
		return false
	}
	return clientWantsKeepAlive
}

type captureReadCloser struct {
	r io.Reader
	c io.Closer
}

func (c *captureReadCloser) Read(p []byte) (int, error) { return c.r.Read(p) }
func (c *captureReadCloser) Close() error               { return c.c.Close() }

func readCaptureBytes(capBuf *limitedCaptureBuffer) ([]byte, bool) {
	if capBuf == nil {
		return nil, false
	}
	return capBuf.buf.Bytes(), capBuf.truncated
}

func (s *Server) recordMITMTraffic(
	kind string,
	req *http.Request,
	host string,
	port int,
	status int,
	start time.Time,
	reqHdr, respHdr http.Header,
	reqBytes, respBytes []byte,
	reqCapTrunc, respCapTrunc bool,
	err error,
) {
	if !s.traffic.Enabled() {
		return
	}
	var method, reqPath string
	if req != nil {
		method = req.Method
		reqPath = redactPath(req.URL.RequestURI())
	}
	var reqText, respText string
	if !reqCapTrunc {
		reqText, reqCapTrunc = redactBodyText(reqBytes, reqHdr.Get("Content-Encoding"), reqHdr.Get("Content-Type"))
	}
	if !respCapTrunc {
		respText, respCapTrunc = redactBodyText(respBytes, respHdr.Get("Content-Encoding"), respHdr.Get("Content-Type"))
	}
	errMsg := ""
	if err != nil {
		errMsg = redactTrafficError(err)
	}
	s.traffic.Record(TrafficEntry{
		Kind:          kind,
		Method:        method,
		Host:          host,
		Port:          port,
		Path:          reqPath,
		Status:        status,
		LatencyMs:     time.Since(start).Milliseconds(),
		Error:         errMsg,
		ReqHeaders:    redactHeaders(reqHdr),
		RespHeaders:   redactHeaders(respHdr),
		ReqBody:       reqText,
		RespBody:      respText,
		ReqTruncated:  reqCapTrunc,
		RespTruncated: respCapTrunc,
	})
}

func (s *Server) recordConnectTraffic(host string, port int, status int, start time.Time, err error) {
	if !s.traffic.Enabled() || isPrivateOrLocalHost(host) {
		return
	}
	errMsg := ""
	if err != nil {
		errMsg = redactTrafficError(err)
	}
	s.traffic.Record(TrafficEntry{
		Kind:      "connect",
		Method:    http.MethodConnect,
		Host:      host,
		Port:      port,
		Status:    status,
		LatencyMs: time.Since(start).Milliseconds(),
		Error:     errMsg,
	})
}

func writeStreamingResponse(dst net.Conn, resp *http.Response, keepAlive bool, capBuf io.Writer) error {
	bw := bufio.NewWriter(dst)
	statusText := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
	if statusText == "" {
		statusText = http.StatusText(resp.StatusCode)
	}
	_, _ = fmt.Fprintf(bw, "HTTP/1.1 %d %s\r\n", resp.StatusCode, statusText)

	useChunked := resp.ContentLength < 0
	for k, vals := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "connection" || lk == "keep-alive" || lk == "transfer-encoding" || lk == "proxy-connection" {
			continue
		}
		if useChunked && lk == "content-length" {
			continue
		}
		for _, v := range vals {
			_, _ = fmt.Fprintf(bw, "%s: %s\r\n", k, v)
		}
	}
	if !useChunked && resp.Header.Get("Content-Length") == "" {
		_, _ = fmt.Fprintf(bw, "Content-Length: %d\r\n", resp.ContentLength)
	}
	if useChunked {
		_, _ = bw.WriteString("Transfer-Encoding: chunked\r\n")
	}
	if keepAlive && !useChunked {
		_, _ = bw.WriteString("Connection: keep-alive\r\n\r\n")
	} else {
		_, _ = bw.WriteString("Connection: close\r\n\r\n")
	}
	if err := bw.Flush(); err != nil {
		return err
	}

	if resp.Request != nil && resp.Request.Method == http.MethodHead {
		return nil
	}
	if !useChunked {
		dstWriter := io.Writer(bw)
		if capBuf != nil {
			dstWriter = io.MultiWriter(bw, capBuf)
		}
		if _, err := io.Copy(dstWriter, resp.Body); err != nil {
			_ = bw.Flush()
			return err
		}
		return bw.Flush()
	}

	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if capBuf != nil {
				_, _ = capBuf.Write(buf[:n])
			}
			if _, wErr := fmt.Fprintf(bw, "%x\r\n", n); wErr != nil {
				return wErr
			}
			if _, wErr := bw.Write(buf[:n]); wErr != nil {
				return wErr
			}
			if _, wErr := bw.WriteString("\r\n"); wErr != nil {
				return wErr
			}
			if fErr := bw.Flush(); fErr != nil {
				return fErr
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
	}
	if _, err := bw.WriteString("0\r\n\r\n"); err != nil {
		return err
	}
	return bw.Flush()
}

func (s *Server) handlePlainHTTP(ctx context.Context, clientConn net.Conn, req *http.Request) {
	start := time.Now()
	defer req.Body.Close()
	targetHost := req.URL.Hostname()
	if targetHost == "" {
		targetHost = extractHostOnly(req.Host)
	}
	port := 80
	if pStr := req.URL.Port(); pStr != "" {
		if p, err := strconv.Atoi(pStr); err == nil {
			port = p
		}
	} else if _, pStr, err := net.SplitHostPort(req.Host); err == nil && pStr != "" {
		if p, err := strconv.Atoi(pStr); err == nil {
			port = p
		}
	}
	if targetHost == "" || netutil.IsSelfProxy(targetHost, port, s.Port()) {
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("invalid or self-loop target"))
		return
	}

	upConn, _, err := s.dialUpstreamWithRetry(ctx, targetHost, port)
	if err != nil {
		if errors.Is(err, errKillSwitch) {
			if !isPrivateOrLocalHost(targetHost) {
				s.recordMITMTraffic("plain_http", req, targetHost, port, http.StatusServiceUnavailable, start, req.Header, nil, nil, nil, false, false, err)
			}
			writeSimpleResponse(clientConn, http.StatusServiceUnavailable, nil, []byte(errKillSwitch.Error()))
			return
		}
		if !isPrivateOrLocalHost(targetHost) {
			s.recordMITMTraffic("plain_http", req, targetHost, port, http.StatusBadGateway, start, req.Header, nil, nil, nil, false, false, err)
		}
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("upstream dial failed"))
		return
	}
	defer upConn.Close()

	outReq := req.Clone(ctx)
	outReq.RequestURI = ""
	outReq.Header.Del("Proxy-Connection")
	outReq.Header.Del("Proxy-Authorization")
	outReq.Header.Set("Connection", "close")
	captureOn := s.traffic.Enabled() && !isPrivateOrLocalHost(targetHost)
	var reqCap, respCap *limitedCaptureBuffer
	if captureOn && outReq.Body != nil && outReq.Body != http.NoBody {
		reqCap = &limitedCaptureBuffer{limit: maxCaptureBodyBytes + 1}
		outReq.Body = &captureReadCloser{r: io.TeeReader(outReq.Body, reqCap), c: outReq.Body}
	}
	if err := outReq.Write(upConn); err != nil {
		if captureOn {
			reqBytes, reqTrunc := readCaptureBytes(reqCap)
			s.recordMITMTraffic("plain_http", req, targetHost, port, http.StatusBadGateway, start, req.Header, nil, reqBytes, nil, reqTrunc, false, err)
		}
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("upstream write failed"))
		return
	}

	upReader := bufio.NewReader(upConn)
	_ = upConn.SetReadDeadline(time.Now().Add(upstreamHeaderTimeout))
	resp, err := http.ReadResponse(upReader, outReq)
	_ = upConn.SetReadDeadline(time.Time{})
	if err != nil {
		if captureOn {
			reqBytes, reqTrunc := readCaptureBytes(reqCap)
			s.recordMITMTraffic("plain_http", req, targetHost, port, http.StatusBadGateway, start, req.Header, nil, reqBytes, nil, reqTrunc, false, err)
		}
		writeSimpleResponse(clientConn, http.StatusBadGateway, nil, []byte("upstream read failed"))
		return
	}
	defer resp.Body.Close()
	if captureOn && resp.Body != nil && resp.Body != http.NoBody {
		respCap = &limitedCaptureBuffer{limit: maxCaptureBodyBytes + 1}
		resp.Body = &captureReadCloser{r: io.TeeReader(resp.Body, respCap), c: resp.Body}
	}
	resp.Header.Set("Connection", "close")
	writeErr := resp.Write(clientConn)
	if captureOn {
		reqBytes, reqTrunc := readCaptureBytes(reqCap)
		respBytes, respTrunc := readCaptureBytes(respCap)
		s.recordMITMTraffic("plain_http", req, targetHost, port, resp.StatusCode, start, req.Header, resp.Header, reqBytes, respBytes, reqTrunc, respTrunc, writeErr)
	}
}

func isGoogleOrCloudCodeHost(host string) bool {
	return netutil.IsGoogleOrCloudCodeHost(host)
}

func isPrivateOrLocalHost(host string) bool {
	if netutil.IsLoopbackHost(host) {
		return true
	}
	clean := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(host), "["), "]")
	if ip := net.ParseIP(clean); ip != nil {
		return ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
	}
	return false
}

func (s *Server) dialUpstreamWithRetry(ctx context.Context, host string, port int) (net.Conn, uint64, error) {
	localTarget := isPrivateOrLocalHost(host)
	var lastErr error
	var lastGen uint64
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, lastGen, ctx.Err()
		}
		upstream, gen, ks := s.upstream.GetWithGen()
		lastGen = gen
		if localTarget {
			upstream = nil
		} else if ks {
			return nil, gen, errKillSwitch
		}
		dCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		conn, err := netutil.DialThroughProxy(dCtx, upstream, host, port, s.opts.Resolver)
		cancel()
		if err == nil {
			return conn, gen, nil
		}
		lastErr = err
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return nil, lastGen, ctx.Err()
			case <-time.After(time.Duration(attempt+1) * dialAttemptDelay):
			}
		}
	}
	return nil, lastGen, lastErr
}

func (b *bufferedConn) CloseWrite() error {
	if cw, ok := b.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}

func (s *Server) dialUpstreamTLS(ctx context.Context, host string, port int) (*tls.Conn, uint64, error) {
	var lastErr error
	var lastGen uint64
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, lastGen, ctx.Err()
		}
		raw, gen, err := s.dialUpstreamWithRetry(ctx, host, port)
		lastGen = gen
		if err != nil {
			return nil, gen, err
		}
		enableTCPKeepAlive(raw)

		var tlsCfg *tls.Config
		if s.opts.UpstreamTLSConfig != nil {
			tlsCfg = s.opts.UpstreamTLSConfig.Clone()
		} else {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		if tlsCfg.ServerName == "" {
			tlsCfg.ServerName = host
		}
		tlsConn := tls.Client(raw, tlsCfg)
		hsCtx, hsCancel := context.WithTimeout(ctx, upstreamHandshakeTimeout)
		err = tlsConn.HandshakeContext(hsCtx)
		hsCancel()
		if err == nil {
			return tlsConn, gen, nil
		}
		_ = raw.Close()
		lastErr = err
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return nil, lastGen, ctx.Err()
			case <-time.After(time.Duration(attempt+1) * dialAttemptDelay):
			}
		}
	}
	return nil, lastGen, lastErr
}

func parseConnectTarget(raw string) (string, int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, fmt.Errorf("empty host")
	}
	if !strings.Contains(s, ":") || (strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) {
		host := strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
		return host, 443, nil
	}
	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return "", 0, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port %q", portStr)
	}
	return host, port, nil
}

func enableTCPKeepAlive(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(30 * time.Second)
	}
}

func idleCopy(dst, src net.Conn, idleTimeout time.Duration) {
	buf := make([]byte, 32*1024)
	for {
		_ = src.SetReadDeadline(time.Now().Add(idleTimeout))
		n, rErr := src.Read(buf)
		if n > 0 {
			_ = dst.SetWriteDeadline(time.Now().Add(idleTimeout))
			if _, wErr := dst.Write(buf[:n]); wErr != nil {
				return
			}
		}
		if rErr != nil {
			return
		}
	}
}

func relayBidirectional(ctx context.Context, a, b net.Conn) {
	enableTCPKeepAlive(a)
	enableTCPKeepAlive(b)

	var wg sync.WaitGroup
	wg.Add(2)

	copySide := func(dst, src net.Conn) {
		defer wg.Done()
		idleCopy(dst, src, relayIdleTimeout)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}

	go copySide(a, b)
	go copySide(b, a)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		_ = a.Close()
		_ = b.Close()
		<-done
	}
}
