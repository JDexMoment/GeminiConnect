package checker

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

// SourceURLs returns subscription URLs for a named preset or custom URL list.
func SourceURLs(source, custom string) ([]string, error) {
	if strings.TrimSpace(custom) != "" {
		var out []string
		for _, part := range strings.Split(custom, ",") {
			if u := strings.TrimSpace(part); u != "" {
				out = append(out, u)
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	key := strings.ToLower(strings.TrimSpace(source))
	if key == "" {
		key = "default"
	}
	urls, ok := FreeSources[key]
	if !ok {
		return nil, fmt.Errorf("unknown subscription source %q", source)
	}
	return urls, nil
}

// FetchSubscription downloads and concatenates subscription text from urls.
func FetchSubscription(ctx context.Context, urls []string, proxy *netutil.ProxyConfig, baseText string, paths *config.Paths) (string, error) {
	return fetchSubscriptionWithOptions(ctx, urls, proxy, baseText, paths, false)
}

func isBlockedSubscriptionIP(ip net.IP, blockPrivate bool) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if blockPrivate && (ip.IsLoopback() || ip.IsPrivate()) {
		return true
	}
	return false
}

func validateSubscriptionURL(ctx context.Context, rawURL string, blockPrivate, hasProxy bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid subscription URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported subscription scheme %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("invalid subscription host")
	}
	clean := &url.URL{
		Scheme:   scheme,
		User:     u.User,
		Host:     u.Host,
		Path:     u.Path,
		RawPath:  u.RawPath,
		RawQuery: u.RawQuery,
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedSubscriptionIP(ip, blockPrivate) {
			return nil, fmt.Errorf("blocked subscription host %s", host)
		}
		return clean, nil
	}
	if blockPrivate {
		lowHost := strings.ToLower(strings.TrimSuffix(host, "."))
		if lowHost == "localhost" || strings.HasSuffix(lowHost, ".localhost") ||
			strings.HasSuffix(lowHost, ".local") || strings.HasSuffix(lowHost, ".internal") {
			return nil, fmt.Errorf("blocked subscription host %s", host)
		}
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		if blockPrivate && !hasProxy {
			return nil, fmt.Errorf("resolve subscription host %s: %w", host, err)
		}
		return clean, nil
	}
	for _, a := range addrs {
		if isBlockedSubscriptionIP(a.IP, blockPrivate) {
			return nil, fmt.Errorf("blocked subscription IP %s for host %s", a.IP.String(), host)
		}
	}
	return clean, nil
}

func fetchSubscriptionWithOptions(ctx context.Context, urls []string, proxy *netutil.ProxyConfig, _ string, _ *config.Paths, blockPrivate bool) (string, error) {
	hasProxy := proxy != nil
	client := netutil.NewHTTPClient(proxy, 20*time.Second, nil)
	if !hasProxy {
		if tr, ok := client.Transport.(*http.Transport); ok && tr.DialContext != nil {
			baseDial := tr.DialContext
			tr.DialContext = func(dialCtx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				if ip := net.ParseIP(host); ip != nil {
					if isBlockedSubscriptionIP(ip, blockPrivate) {
						return nil, fmt.Errorf("blocked subscription IP %s", ip.String())
					}
					return baseDial(dialCtx, network, net.JoinHostPort(ip.String(), port))
				}
				addrs, err := net.DefaultResolver.LookupIPAddr(dialCtx, host)
				if err != nil {
					return nil, err
				}
				for _, a := range addrs {
					if isBlockedSubscriptionIP(a.IP, blockPrivate) {
						return nil, fmt.Errorf("blocked subscription IP %s for host %s", a.IP.String(), host)
					}
				}
				if len(addrs) == 0 {
					return nil, fmt.Errorf("no IP addresses resolved for %s", host)
				}
				return baseDial(dialCtx, network, net.JoinHostPort(addrs[0].IP.String(), port))
			}
		}
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		_, err := validateSubscriptionURL(req.Context(), req.URL.String(), blockPrivate, hasProxy)
		return err
	}
	defer client.CloseIdleConnections()
	var parts []string
	var lastErr error
	for _, u := range urls {
		parsedURL, err := validateSubscriptionURL(ctx, u, blockPrivate, hasProxy)
		if err != nil {
			lastErr = err
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "v2rayN/6.0")
		req.Header.Set("Accept", "*/*")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, rErr := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
		_ = resp.Body.Close()
		if rErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("fetch %s: status %d", u, resp.StatusCode)
			continue
		}
		parts = append(parts, string(body))
	}
	if len(parts) == 0 {
		if lastErr != nil {
			return "", lastErr
		}
		return "", fmt.Errorf("no subscription content fetched")
	}
	return strings.Join(parts, "\n"), nil
}

// IsSubscriptionURL reports whether raw looks like an http(s) subscription
// endpoint (as opposed to a bare proxy link).
func IsSubscriptionURL(raw string) bool { return isSubscriptionURL(raw) }

func isSubscriptionURL(raw string) bool {
	s := strings.TrimSpace(raw)
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return false
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	// A bare http(s)://host:port with no path/query is likely a direct HTTP proxy.
	// Any URL without an explicit port, or with a non-root path/query, is a subscription URL.
	if u.Port() == "" {
		return true
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return true
	}
	// An https://domain:port URL without credentials or IP host is typically a subscription endpoint.
	return strings.EqualFold(u.Scheme, "https") && u.User == nil && net.ParseIP(u.Hostname()) == nil
}

// LoadInputText loads links from an inline spec, file path, subscription URL(s), or preset source.
func LoadInputText(ctx context.Context, inputSpec, source, custom string, proxy *netutil.ProxyConfig, baseText string, paths *config.Paths) (string, error) {
	return LoadInputTextWithOptions(ctx, inputSpec, source, custom, proxy, baseText, paths, true, false)
}

// LoadInputTextWithOptions loads links with explicit control over local file reads and private subscription hosts.
func LoadInputTextWithOptions(ctx context.Context, inputSpec, source, custom string, proxy *netutil.ProxyConfig, baseText string, paths *config.Paths, allowFilePath, blockPrivateSub bool) (string, error) {
	spec := strings.TrimSpace(inputSpec)
	if spec != "" {
		if !strings.ContainsAny(spec, "\r\n") {
			if allowFilePath {
				if info, err := os.Stat(spec); err == nil && !info.IsDir() {
					if info.Size() > 10*1024*1024 {
						return "", fmt.Errorf("input file exceeds 10MB limit")
					}
					data, err := os.ReadFile(spec)
					if err != nil {
						return "", err
					}
					return string(data), nil
				}
			}
			if isSubscriptionURL(spec) {
				return fetchSubscriptionWithOptions(ctx, []string{spec}, proxy, baseText, paths, blockPrivateSub)
			}
		}

		// Support multi-line input containing subscription URLs alongside or instead of direct links.
		var subURLs []string
		var otherLines []string
		for _, line := range strings.Split(spec, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if isSubscriptionURL(trimmed) {
				subURLs = append(subURLs, trimmed)
			} else {
				otherLines = append(otherLines, trimmed)
			}
		}
		if len(subURLs) > 0 {
			fetched, err := fetchSubscriptionWithOptions(ctx, subURLs, proxy, baseText, paths, blockPrivateSub)
			if err != nil {
				if len(otherLines) == 0 || len(ExtractLinks(strings.Join(otherLines, "\n"), false, false)) == 0 {
					return "", err
				}
			}
			if fetched != "" {
				otherLines = append(otherLines, fetched)
			}
			return strings.Join(otherLines, "\n"), nil
		}
		return spec, nil
	}
	urls, err := SourceURLs(source, custom)
	if err != nil {
		return "", err
	}
	return fetchSubscriptionWithOptions(ctx, urls, proxy, baseText, paths, blockPrivateSub)
}

// ScanConfigs concurrently checks all extracted configs/IPs and returns sorted results.
func ScanConfigs(ctx context.Context, rawText string, opts ScanOptions) ([]ConfigResult, error) {
	links := ExtractLinks(rawText, opts.Shuffle, opts.AllowBareIPs)
	if len(links) == 0 {
		return nil, fmt.Errorf("no valid links or IPs found")
	}

	conc := opts.Concurrency
	if conc <= 0 {
		conc = 12
	}
	if conc > len(links) {
		conc = len(links)
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}

	scanCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]ConfigResult, len(links))
	jobs := make(chan int, len(links))
	for i := range links {
		jobs <- i
	}
	close(jobs)

	var doneCount atomic.Int32
	var okCount atomic.Int32
	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if scanCtx.Err() != nil {
					return
				}
				res := checkSingleEntry(scanCtx, idx, links[idx], opts)
				results[idx] = res
				if opts.MaxOK > 0 && res.Status == "ok" {
					n := int(okCount.Add(1))
					if n <= opts.MaxOK && opts.OnProgress != nil {
						opts.OnProgress(int(doneCount.Add(1)), len(links), res)
					}
					if n >= opts.MaxOK {
						cancel()
					}
					continue
				}
				if scanCtx.Err() == nil && opts.OnProgress != nil {
					opts.OnProgress(int(doneCount.Add(1)), len(links), res)
				}
			}
		}()
	}
	wg.Wait()

	checked := make([]ConfigResult, 0, len(results))
	for _, r := range results {
		if r.Status != "" {
			checked = append(checked, r)
		}
	}
	sortResults(checked)
	return checked, nil
}

func checkSingleEntry(ctx context.Context, idx int, link string, opts ScanOptions) ConfigResult {
	baseRes := ConfigResult{Index: idx, Link: link, Name: link, Status: "error"}

	// Clean IP mode when bare IP token is paired with BaseText
	if ip, port, ok := ParseCleanIPToken(link); ok {
		if strings.TrimSpace(opts.BaseText) == "" {
			baseRes.Err = "clean IP requires base config"
			return baseRes
		}
		base, err := ParseBase(opts.BaseText)
		if err != nil {
			baseRes.Err = err.Error()
			return baseRes
		}
		if err := ApplyProfile(base.Outbounds, opts.Profile); err != nil {
			baseRes.Err = err.Error()
			return baseRes
		}
		SetAddr(base.Outbounds[0], ip, port)
		return runXrayCheck(ctx, idx, link, fmt.Sprintf("%s:%d", ip, port), "clean-ip", base.Outbounds, opts)
	}

	label, proto, directProxy, outs, stopFrag, err := BuildTunnelOutbounds(ctx, link, opts.BaseText, opts.Profile)
	if stopFrag != nil {
		defer stopFrag()
	}
	if err != nil {
		baseRes.Err = err.Error()
		return baseRes
	}
	baseRes.Name = label
	baseRes.Protocol = proto

	if directProxy != "" {
		cfg, err := netutil.ParseProxyURL(directProxy)
		if err != nil {
			baseRes.Err = err.Error()
			return baseRes
		}
		res := CheckConnection(ctx, cfg, opts)
		res.Index = idx
		res.Name = label
		res.Protocol = proto
		res.Link = link
		return res
	}

	return runXrayCheck(ctx, idx, link, label, proto, outs, opts)
}

func runXrayCheck(ctx context.Context, idx int, link, label, proto string, outs []map[string]any, opts ScanOptions) ConfigResult {
	res := ConfigResult{Index: idx, Name: label, Protocol: proto, Link: link, Status: "error"}
	if opts.XrayBin == "" {
		res.Err = "xray binary not found"
		return res
	}
	inst, err := StartXrayInstance(ctx, opts.XrayBin, outs, 5*time.Second)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	defer inst.Close()

	socksCfg, err := netutil.ParseProxyURL(inst.SocksURL())
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res = CheckConnection(ctx, socksCfg, opts)
	res.Index = idx
	res.Name = label
	res.Protocol = proto
	res.Link = link
	return res
}

func statusRank(s string) int {
	switch s {
	case "ok":
		return 0
	case "reachable":
		return 1
	case "blocked":
		return 2
	default:
		return 3
	}
}

func sortResults(results []ConfigResult) {
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i], results[j]
		ra, rb := statusRank(a.Status), statusRank(b.Status)
		if ra != rb {
			return ra < rb
		}
		dcA := a.Geo != nil && a.Geo.IsDatacenter
		dcB := b.Geo != nil && b.Geo.IsDatacenter
		if dcA != dcB {
			return !dcA
		}
		v6A := a.Geo != nil && a.Geo.IsIPv6
		v6B := b.Geo != nil && b.Geo.IsIPv6
		if v6A != v6B {
			return !v6A
		}
		if a.LatencyMs != b.LatencyMs {
			return a.LatencyMs < b.LatencyMs
		}
		return a.Index < b.Index
	})
}
