package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/checker"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

type diagnosticStepResult struct {
	Layer       string                   `json:"layer"`
	Target      string                   `json:"target"`
	OK          bool                     `json:"ok"`
	LatencyMs   int64                    `json:"latency_ms"`
	Summary     string                   `json:"summary"`
	ErrorDetail *accounts.GoogleAPIError `json:"error_detail,omitempty"`
}

func (s *Server) handleGoogleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var steps []diagnosticStepResult

	// 1. Local CA & Bundle Integrity
	caStart := time.Now()
	caBundleOK := false
	caSummary := "ca-bundle.pem missing"
	if s.opts.Paths != nil {
		if info, err := os.Stat(s.opts.Paths.CABundle()); err == nil && info.Size() > 0 {
			caBundleOK = true
			caSummary = "ca-bundle.pem present and non-empty"
		}
	}
	steps = append(steps, diagnosticStepResult{
		Layer:     "tls_ca_bundle",
		Target:    "ca-bundle.pem",
		OK:        caBundleOK,
		LatencyMs: time.Since(caStart).Milliseconds(),
		Summary:   caSummary,
	})

	// 2. Local MITM Proxy Health
	proxyStart := time.Now()
	port := launcher.FindHealthyPort(s.opts.PreferredPort, s.opts.Paths, true)
	proxySummary := "not running"
	if port > 0 {
		proxySummary = "healthy"
	}
	steps = append(steps, diagnosticStepResult{
		Layer:     "local_mitm_proxy",
		Target:    "127.0.0.1",
		OK:        port > 0,
		LatencyMs: time.Since(proxyStart).Milliseconds(),
		Summary:   proxySummary,
	})

	// 3. DNS Resolution Check for Google Endpoints (concurrent to fit budget)
	dnsHosts := []string{
		"oauth2.googleapis.com",
		"accounts.google.com",
		"daily-cloudcode-pa.googleapis.com",
		"generativelanguage.googleapis.com",
		"aisandbox-pa.googleapis.com",
		"gemini.google.com",
	}
	dnsSteps := make([]diagnosticStepResult, len(dnsHosts))
	var dnsWG sync.WaitGroup
	for i, host := range dnsHosts {
		dnsWG.Add(1)
		go func(idx int, h string) {
			defer dnsWG.Done()
			dnsStart := time.Now()
			dCtx, dCancel := context.WithTimeout(ctx, 4*time.Second)
			ips, err := net.DefaultResolver.LookupHost(dCtx, h)
			dCancel()
			if err != nil {
				dnsSteps[idx] = diagnosticStepResult{
					Layer:       "dns",
					Target:      h,
					OK:          false,
					LatencyMs:   time.Since(dnsStart).Milliseconds(),
					Summary:     "DNS lookup failed",
					ErrorDetail: accounts.ClassifyTransportError("LookupHost", err),
				}
				return
			}
			resolved := ""
			var parsedIPs []net.IP
			for _, ipStr := range ips {
				if resolved == "" {
					resolved = ipStr
				}
				if ip := net.ParseIP(ipStr); ip != nil {
					parsedIPs = append(parsedIPs, ip)
				}
			}
			poisoned := netutil.IsPoisonedOrPrivateDNS(parsedIPs)
			summary := "Resolved " + resolved
			var detail *accounts.GoogleAPIError
			if poisoned {
				summary = "Resolved " + resolved + " (poisoned/non-public DNS; DoH fallback active)"
				detail = &accounts.GoogleAPIError{
					Code:        accounts.ErrCodeDNSFailure,
					Category:    accounts.ErrCategoryNetwork,
					Message:     summary,
					Explanation: "System DNS returned a non-public or sinkhole IP instead of a valid Google address.",
					Suggestion:  "AgyConnect's proxy automatically falls back to DoH (1.1.1.1 / 8.8.8.8); disable NordVPN Threat Protection or use AgyConnect's built-in VPN for clean system DNS.",
				}
			}
			dnsSteps[idx] = diagnosticStepResult{
				Layer:       "dns",
				Target:      h,
				OK:          !poisoned,
				LatencyMs:   time.Since(dnsStart).Milliseconds(),
				Summary:     summary,
				ErrorDetail: detail,
			}
		}(i, host)
	}
	dnsWG.Wait()
	steps = append(steps, dnsSteps...)

	// 4. Upstream Proxy / VPN & Gemini API Edge Probe
	var proxyCfg *netutil.ProxyConfig
	if raw := vpn.GetActiveProxyURL(s.opts.Paths); raw != "" {
		proxyCfg, _ = netutil.ParseProxyURL(raw)
	}
	status, reachMs, reachErr := checker.ProbeReachDetailed(ctx, proxyCfg, 8*time.Second)
	var reachDetail *accounts.GoogleAPIError
	reachSummary := "Reachable (HTTP 400 expected)"
	if reachErr != nil {
		reachSummary = reachErr.Error()
		if status > 0 {
			reachDetail = accounts.ClassifyGoogleHTTPResponse("ProbeReach", status, nil, []byte(reachSummary))
		} else {
			reachDetail = accounts.ClassifyTransportError("ProbeReach", reachErr)
		}
	}
	steps = append(steps, diagnosticStepResult{
		Layer:       "google_api_edge",
		Target:      "generativelanguage.googleapis.com",
		OK:          reachErr == nil,
		LatencyMs:   reachMs,
		Summary:     reachSummary,
		ErrorDetail: reachDetail,
	})

	// 5. Active Account Store Consistency & OAuth / CloudCode Check
	var doc *accounts.DoctorReport
	var active accounts.ActiveStatus
	acctStep := diagnosticStepResult{
		Layer:   "account_session",
		Target:  "",
		OK:      false,
		Summary: "No active session",
	}
	if s.accounts != nil {
		doc, _ = s.accounts.DoctorAccounts()
		active, _ = s.accounts.GetActiveStatus()
		acctStep.Target = active.Email
		acctStep.OK = active.SignedIn && (doc == nil || doc.Healthy)
		if active.SignedIn {
			qc := s.quotaClient()
			if qc.HTTP != nil {
				defer qc.HTTP.CloseIdleConnections()
			}
			qStart := time.Now()
			snap, err := s.accounts.RefreshAccountQuota(ctx, qc, active.ProfileName)
			acctStep.LatencyMs = time.Since(qStart).Milliseconds()
			if err != nil {
				acctStep.OK = false
				acctStep.Summary = err.Error()
				var ge *accounts.GoogleAPIError
				if errors.As(err, &ge) {
					acctStep.ErrorDetail = ge
				}
			} else if snap != nil && snap.Error != "" {
				acctStep.OK = false
				acctStep.Summary = snap.Error
			} else {
				acctStep.OK = true
				acctStep.Summary = "OAuth & CloudCode quota verified"
			}
		}
	}
	if accounts.IsQuotaRefreshDeferred(acctStep.Summary) {
		acctStep.ErrorDetail = &accounts.GoogleAPIError{
			Code:        accounts.ErrCodeAuthInvalid,
			Category:    accounts.ErrCategoryAuth,
			Message:     acctStep.Summary,
			Explanation: "OAuth refresh is required but deferred while Antigravity owns the running session.",
			Suggestion:  "Close Antigravity briefly and re-run diagnostics or Refresh Credits to refresh and cache a new access token.",
		}
	}
	steps = append(steps, acctStep)

	// 6. Antigravity Language Server Log Inspection
	lsStart := time.Now()
	lsPath := launcher.FindAntigravityLSLogPath()
	lsStep := diagnosticStepResult{
		Layer:     "antigravity_ls_log",
		Target:    lsPath,
		OK:        true,
		LatencyMs: time.Since(lsStart).Milliseconds(),
		Summary:   "language_server.log not found (IDE not launched yet)",
	}
	if lsPath != "" {
		if lsLines, err := launcher.TailAntigravityLSLog(lsPath, 200); err == nil {
			lsSum := launcher.AnalyzeAntigravityLSLog(lsLines)
			lsStep.LatencyMs = time.Since(lsStart).Milliseconds()
			lsStep.Summary = lsSum.Summary
			if lsSum.IssueCode != "" {
				lsStep.OK = false
				cat := accounts.ErrCategoryAuth
				switch lsSum.IssueCode {
				case "UNSUPPORTED_LOCATION", "ACCOUNT_LOCATION_RESTRICTED":
					cat = accounts.ErrCategoryEligibility
				case "SOCKET_ACCESS_DENIED", "WEBCHANNEL_DISCONNECT":
					cat = accounts.ErrCategoryNetwork
				case "MODEL_NOT_FOUND":
					cat = accounts.ErrCategorySchema
				case "GOOGLE_QUOTA_429":
					cat = accounts.ErrCategoryRateLimit
				case "GOOGLE_SAFETY_FILTER", "GOOGLE_OVERLOAD_503", "GOOGLE_NOT_FOUND_404", "GOOGLE_INTERNAL_500":
					cat = accounts.ErrCategoryUpstream
				}
				msg := lsSum.LastErrorLine
				if redacted := redactLogLines([]string{msg}); len(redacted) > 0 {
					msg = redacted[0]
				}
				lsStep.ErrorDetail = &accounts.GoogleAPIError{
					Code:        lsSum.IssueCode,
					Category:    cat,
					Message:     msg,
					Explanation: lsSum.Summary,
					Suggestion:  lsSum.Suggestion,
				}
			}
		}
	}
	steps = append(steps, lsStep)

	for _, st := range steps {
		if !st.OK {
			comp := "antigravity"
			if st.Layer == "dns" || st.Layer == "local_mitm_proxy" {
				comp = "route"
			}
			config.DefaultLogger().Log("WARN", comp, "google diagnostic failed layer=%s target=%s summary=%q", st.Layer, st.Target, st.Summary)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"checked_at":     time.Now().UTC().Format(time.RFC3339),
		"active_account": active,
		"store_doctor":   doc,
		"steps":          steps,
	})
}
