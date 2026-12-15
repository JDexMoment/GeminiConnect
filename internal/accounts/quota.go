package accounts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
)

const (
	defaultCloudCodeAPI    = "https://daily-cloudcode-pa.googleapis.com/v1internal:"
	defaultGCPCloudCodeAPI = "https://cloudcode-pa.googleapis.com/v1internal:"
	defaultOAuthTokenURL   = "https://oauth2.googleapis.com/token"

	wifOAuthClientID = "a2a6f0e3e-3ff0-462b-869a-47277df4c806"

	cloudClientVersion = "2.35.2"
	cloudClientCL      = "1030252320"

	poolGemini     = "gemini"
	poolArgon      = "argon"
	poolThirdParty = "third_party"
)

func envOAuthClientID(authMethod string) string {
	if strings.EqualFold(authMethod, "gcp") {
		if v := strings.TrimSpace(os.Getenv("AGY_GCP_OAUTH_CLIENT_ID")); v != "" {
			return v
		}
	}
	return strings.TrimSpace(os.Getenv("AGY_OAUTH_CLIENT_ID"))
}

func envOAuthClientSecret(authMethod string) string {
	if strings.EqualFold(authMethod, "gcp") {
		if v := strings.TrimSpace(os.Getenv("AGY_GCP_OAUTH_CLIENT_SECRET")); v != "" {
			return v
		}
	}
	return strings.TrimSpace(os.Getenv("AGY_OAUTH_CLIENT_SECRET"))
}

var tierDisplayNames = map[string]string{
	"free-tier":          "Free",
	"g1-pro-tier":        "Google AI Pro",
	"g1-ultra-tier":      "Google AI Ultra",
	"g1-ultra-lite-tier": "Google AI Ultra Lite",
}

var (
	quotaIDRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,31}$`)
	quotaWindowRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,15}$`)
)

// QuotaClient queries Google Cloud Code Assist for account tier and remaining quota buckets.
type QuotaClient struct {
	HTTP                       *http.Client
	OAuthURL                   string
	CloudCodeURL               string
	GCPCloudURL                string
	Now                        func() time.Time
	DisableLocalOAuthDiscovery bool
}

var defaultQuotaDoH = netutil.NewDoHResolver()

// NewQuotaClient creates a QuotaClient with default Google endpoints.
func NewQuotaClient(httpClient *http.Client) *QuotaClient {
	if httpClient == nil {
		httpClient = netutil.NewHTTPClient(nil, 15*time.Second, defaultQuotaDoH)
	}
	return &QuotaClient{
		HTTP:         httpClient,
		OAuthURL:     defaultOAuthTokenURL,
		CloudCodeURL: defaultCloudCodeAPI,
		GCPCloudURL:  defaultGCPCloudCodeAPI,
	}
}

func (c *QuotaClient) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *QuotaClient) cloudUserAgent() string {
	return fmt.Sprintf("antigravity/hub/%s (aidev_client; os_type=%s; arch=%s; cl=%s)", cloudClientVersion, runtime.GOOS, runtime.GOARCH, cloudClientCL)
}

func (c *QuotaClient) cloudEndpoint(authMethod string) string {
	if strings.EqualFold(strings.TrimSpace(authMethod), "gcp") && c.GCPCloudURL != "" {
		return c.GCPCloudURL
	}
	if c.CloudCodeURL != "" {
		return c.CloudCodeURL
	}
	return defaultCloudCodeAPI
}

// FetchQuotaForState fetches the current quota snapshot for the credentials in state.
// If the OAuth access token was refreshed, it updates state in place and returns stateUpdated=true.
func (c *QuotaClient) FetchQuotaForState(ctx context.Context, state *LiveState) (*QuotaSnapshot, bool) {
	return c.fetchQuotaForState(ctx, state, nil)
}

var errQuotaRefreshDeferred = errors.New("OAuth refresh deferred while Antigravity is running or changing accounts")

// IsQuotaRefreshDeferred reports whether msg indicates OAuth refresh was deferred
// because Antigravity is currently running or an account switch is in progress.
func IsQuotaRefreshDeferred(msg string) bool {
	return strings.TrimSpace(msg) == errQuotaRefreshDeferred.Error()
}

func (c *QuotaClient) fetchQuotaForState(ctx context.Context, state *LiveState, canRefresh func() bool) (*QuotaSnapshot, bool) {
	return c.fetchQuotaWithRefresh(ctx, state, canRefresh == nil || canRefresh(), func() (string, string, bool, error) {
		return c.ensureAccessToken(ctx, state, true, canRefresh)
	})
}

func (c *QuotaClient) fetchQuotaWithRefresh(ctx context.Context, state *LiveState, mayRefresh bool, refresh func() (string, string, bool, error)) (*QuotaSnapshot, bool) {
	now := c.now()
	snap := &QuotaSnapshot{
		ObservedAt: now.Format(time.RFC3339),
	}
	if state == nil {
		snap.Error = "no credential state"
		return snap, false
	}

	cands := collectTokenCandidates(*state)
	if len(cands) == 0 {
		snap.Error = "no OAuth token found in saved profile"
		return snap, false
	}

	choices := usableAccessTokens(cands, c.now(), mayRefresh)

	var (
		access     string
		authMethod string
		updated    bool
		project    string
		tier       *QuotaTier
		err        error
	)
	for _, ch := range choices {
		access, authMethod = ch.access, ch.authMethod
		project, tier, err = c.fetchProjectAndTier(ctx, access, authMethod)
		if tier != nil {
			snap.Tier = tier
		}
		if !isUnauthorizedQuotaErr(err) {
			break
		}
	}
	if len(choices) == 0 || isUnauthorizedQuotaErr(err) {
		// A failed renewal supersedes the original access-token 401.
		access, authMethod, updated, err = refresh()
		if err == nil {
			project, tier, err = c.fetchProjectAndTier(ctx, access, authMethod)
			if tier != nil {
				snap.Tier = tier
			}
		}
	}
	if err != nil {
		snap.Error = err.Error()
		var httpErr *cloudHTTPError
		var ge *GoogleAPIError
		var reauthErr *reauthRequiredError
		if errors.As(err, &reauthErr) {
			snap.ReauthReq = true
		} else if errors.As(err, &httpErr) && httpErr.Status == http.StatusUnauthorized {
			snap.ReauthReq = true
		} else if errors.As(err, &ge) && (ge.HTTPStatus == http.StatusUnauthorized || ge.ReauthRequired) {
			snap.ReauthReq = true
		}
		return snap, updated
	}
	snap.Project = project

	var (
		summary    map[string]any
		summaryErr error
		models     map[string]any
		modelsErr  error
		wg         sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		summary, summaryErr = c.cloudPost(ctx, access, authMethod, "retrieveUserQuotaSummary", map[string]any{"project": project})
	}()
	go func() {
		defer wg.Done()
		models, modelsErr = c.cloudPost(ctx, access, authMethod, "fetchAvailableModels", map[string]any{"project": project})
	}()
	wg.Wait()

	if summaryErr != nil && modelsErr != nil {
		snap.Error = summaryErr.Error()
		return snap, updated
	}

	groups := parseQuotaGroupsFromSummary(summary, now)
	if modelsErr == nil && models != nil {
		groups = mergeModelFallbacks(groups, models, now)
	}
	if len(groups) == 0 {
		snap.Error = "no quota groups returned"
		return snap, updated
	}

	snap.Groups = groups
	snap.VerificationWarning = !hasWeeklyQuotaBucket(groups)
	return snap, updated
}

func hasWeeklyQuotaBucket(groups []QuotaGroup) bool {
	for _, g := range groups {
		for _, b := range g.Buckets {
			if !b.Synthetic && strings.EqualFold(strings.TrimSpace(b.Window), "weekly") {
				return true
			}
		}
	}
	return false
}

type reauthRequiredError struct {
	msg string
}

func (e *reauthRequiredError) Error() string { return e.msg }

type cloudHTTPError struct {
	Method string
	Status int
	Body   string
}

func (e *cloudHTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s HTTP %d: %s", e.Method, e.Status, e.Body)
	}
	return fmt.Sprintf("%s HTTP %d", e.Method, e.Status)
}

type tokenSource struct {
	kind    string // "keyring", "file", "db"
	key     string // file key or dbPath
	dbField string
	raw     string
}

type tokenCandidate struct {
	src      tokenSource
	decoded  map[string]any
	inner    map[string]any
	priority int
}

func collectTokenCandidates(state LiveState) []tokenCandidate {
	sources := make([]tokenSource, 0, 9)
	if strings.TrimSpace(state.UnifiedKeyring) != "" {
		sources = append(sources, tokenSource{kind: "unified_keyring", raw: state.UnifiedKeyring})
	}
	if strings.TrimSpace(state.Keyring) != "" {
		sources = append(sources, tokenSource{kind: "keyring", raw: state.Keyring})
	}
	for _, k := range []string{"cliToken", "standaloneToken", "oauthCreds"} {
		if v := strings.TrimSpace(state.Files[k]); v != "" {
			sources = append(sources, tokenSource{kind: "file", key: k, raw: v})
		}
	}
	var dbPaths []string
	for p := range state.DBs {
		dbPaths = append(dbPaths, p)
	}
	sort.Strings(dbPaths)
	for _, p := range dbPaths {
		kvs := state.DBs[p]
		for _, field := range []string{"antigravityUnifiedStateSync.oauthToken", "google.google-antigravity"} {
			if v := strings.TrimSpace(kvs[field]); v != "" {
				sources = append(sources, tokenSource{kind: "db", key: p, dbField: field, raw: v})
			}
		}
	}

	out := make([]tokenCandidate, 0, len(sources))
	for _, cand := range sources {
		decoded := DecodeTokenPayload(cand.raw)
		if decoded == nil {
			continue
		}
		inner := unwrapTokenObject(decoded)
		if inner == nil {
			continue
		}
		hasRefresh := strVal(inner, "refresh_token", "refreshToken") != ""
		hasAccess := strVal(inner, "access_token", "accessToken") != ""
		if !hasRefresh && !hasAccess {
			continue
		}
		prio := 2
		if hasRefresh {
			if detectOAuthClientID(decoded, inner) != "" {
				prio = 0
			} else {
				prio = 1
			}
		}
		out = append(out, tokenCandidate{
			src:      cand,
			decoded:  decoded,
			inner:    inner,
			priority: prio,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].priority < out[j].priority
	})
	return out
}

func unwrapTokenObject(decoded map[string]any) map[string]any {
	if decoded == nil {
		return nil
	}
	if strVal(decoded, "refresh_token", "refreshToken", "access_token", "accessToken") != "" {
		return decoded
	}
	for _, k := range []string{"token", "credentials", "oauth", "auth"} {
		if sub, ok := decoded[k].(map[string]any); ok {
			if found := unwrapTokenObject(sub); found != nil {
				return found
			}
		}
	}
	return nil
}

type accessTokenChoice struct {
	access     string
	authMethod string
	rank       int
	remaining  time.Duration
}

func isUnauthorizedQuotaErr(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *cloudHTTPError
	var ge *GoogleAPIError
	if errors.As(err, &httpErr) && httpErr.Status == http.StatusUnauthorized {
		return true
	}
	if errors.As(err, &ge) && (ge.HTTPStatus == http.StatusUnauthorized || ge.ReauthRequired) {
		return true
	}
	return false
}

// usableAccessTokens returns non-expired (or unknown-expiry) access tokens ordered freshest first.
func usableAccessTokens(cands []tokenCandidate, now time.Time, mayRefresh bool) []accessTokenChoice {
	var choices []accessTokenChoice
	for _, cand := range cands {
		access := strVal(cand.inner, "access_token", "accessToken")
		if access == "" {
			continue
		}
		exp, ok := parseTokenExpiry(cand.inner)
		remaining := exp.Sub(now)
		rank := -1
		switch {
		case ok && remaining > 60*time.Second:
			rank = 0
		case !mayRefresh && ok && remaining > 0:
			rank = 1
		case !ok:
			rank = 2
		}
		if rank >= 0 {
			choices = append(choices, accessTokenChoice{
				access:     access,
				authMethod: detectAuthMethod(cand.decoded, cand.inner),
				rank:       rank,
				remaining:  remaining,
			})
		}
	}
	sort.SliceStable(choices, func(i, j int) bool {
		if choices[i].rank != choices[j].rank {
			return choices[i].rank < choices[j].rank
		}
		if choices[i].rank < 2 && choices[i].remaining != choices[j].remaining {
			return choices[i].remaining > choices[j].remaining
		}
		return false
	})
	seen := make(map[string]bool, len(choices))
	out := make([]accessTokenChoice, 0, len(choices))
	for _, ch := range choices {
		key := ch.authMethod + "\x00" + ch.access
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ch)
	}
	return out
}

func (c *QuotaClient) ensureAccessToken(ctx context.Context, state *LiveState, forceRefresh bool, canRefresh func() bool) (accessToken, authMethod string, updated bool, err error) {
	cands := collectTokenCandidates(*state)
	if len(cands) == 0 {
		return "", "", false, fmt.Errorf("no OAuth token found in saved profile")
	}

	mayRefresh := canRefresh == nil || canRefresh()
	if !forceRefresh {
		if choices := usableAccessTokens(cands, c.now(), mayRefresh); len(choices) > 0 {
			return choices[0].access, choices[0].authMethod, false, nil
		}
	}
	if !mayRefresh {
		return "", "", false, errQuotaRefreshDeferred
	}

	var lastErr error
	for _, cand := range cands {
		refresh := strVal(cand.inner, "refresh_token", "refreshToken")
		if refresh == "" {
			if lastErr == nil {
				lastErr = &reauthRequiredError{msg: "refresh token unavailable; re-login required"}
			}
			continue
		}
		clientID := detectOAuthClientID(cand.decoded, cand.inner)
		var (
			access string
			result map[string]any
			refErr error
		)
		if clientID != "" {
			access, result, refErr = c.refreshOAuthToken(ctx, cand.decoded, cand.inner, clientID, refresh)
		} else if !c.DisableLocalOAuthDiscovery && (c.OAuthURL == "" || c.OAuthURL == defaultOAuthTokenURL) {
			access, result, refErr = c.refreshWithDiscoveredClients(ctx, refresh)
		} else {
			refErr = fmt.Errorf("access token expired (OAuth client_id unavailable)")
		}
		if refErr != nil {
			if lastErr == nil {
				lastErr = refErr
			} else {
				var reauth *reauthRequiredError
				if errors.As(refErr, &reauth) {
					lastErr = refErr
				}
			}
			continue
		}

		method := detectAuthMethod(cand.decoded, cand.inner)
		// The caller may have shared its original snapshot across quota probes.
		state.Files = maps.Clone(state.Files)
		state.DBs = maps.Clone(state.DBs)
		for path, values := range state.DBs {
			state.DBs[path] = maps.Clone(values)
		}
		c.applyRefreshedFields(cand.inner, result, true)
		syncUpdated := writeBackTokenSource(state, cand.src, cand.decoded)
		targetEmail := findEmailInMap(cand.decoded, 0)
		for _, other := range cands {
			if other.src.kind == cand.src.kind && other.src.key == cand.src.key && other.src.dbField == cand.src.dbField {
				continue
			}
			otherEmail := findEmailInMap(other.decoded, 0)
			if targetEmail != "" && otherEmail != "" && NormalizeEmail(targetEmail) != NormalizeEmail(otherEmail) {
				continue
			}
			otherClientID := detectOAuthClientID(other.decoded, other.inner)
			if clientID != "" && otherClientID != "" && clientID != otherClientID {
				continue
			}
			otherRefresh := strVal(other.inner, "refresh_token", "refreshToken")
			sameGrant := otherRefresh == refresh
			// A store with access-only credentials can follow the same known account.
			if !sameGrant && (otherRefresh != "" || targetEmail == "" || otherEmail != targetEmail) {
				continue
			}
			c.applyRefreshedFields(other.inner, result, sameGrant)
			if writeBackTokenSource(state, other.src, other.decoded) {
				syncUpdated = true
			}
		}
		return access, method, syncUpdated, nil
	}

	if lastErr != nil {
		return "", "", false, lastErr
	}
	return "", "", false, &reauthRequiredError{msg: "refresh token unavailable; re-login required"}
}

func (c *QuotaClient) refreshWithDiscoveredClients(ctx context.Context, refresh string) (string, map[string]any, error) {
	pairs := discoverLocalOAuthPairs()
	if len(pairs) == 0 {
		return "", nil, fmt.Errorf("access token expired (OAuth client_id unavailable)")
	}
	tryPair := func(p oauthClientPair) (string, map[string]any, error) {
		return c.refreshOAuthTokenWithCreds(ctx, p.ClientID, p.ClientSecret, refresh)
	}

	var triedWinning *oauthClientPair
	var reauthErr error
	if w, ok := getWinningOAuthPair(); ok {
		access, result, err := tryPair(w)
		if err == nil {
			return access, result, nil
		}
		var reauth *reauthRequiredError
		if errors.As(err, &reauth) {
			reauthErr = err
		}
		triedWinning = &w
	}

	var lastErr error
	for _, p := range pairs {
		if triedWinning != nil && p == *triedWinning {
			continue
		}
		access, result, err := tryPair(p)
		if err == nil {
			setWinningOAuthPair(p)
			return access, result, nil
		}
		lastErr = err
		var reauth *reauthRequiredError
		if errors.As(err, &reauth) && reauthErr == nil {
			reauthErr = err
		}
	}
	if reauthErr != nil {
		return "", nil, reauthErr
	}
	if lastErr != nil {
		return "", nil, lastErr
	}
	return "", nil, fmt.Errorf("access token expired (OAuth client_id unavailable)")
}

func (c *QuotaClient) refreshOAuthToken(ctx context.Context, decoded, inner map[string]any, clientID, refresh string) (string, map[string]any, error) {
	secret := ""
	if clientID != wifOAuthClientID {
		secret = detectOAuthClientSecret(decoded, inner)
	}
	return c.refreshOAuthTokenWithCreds(ctx, clientID, secret, refresh)
}

func (c *QuotaClient) refreshOAuthTokenWithCreds(ctx context.Context, clientID, clientSecret, refresh string) (string, map[string]any, error) {
	form := url.Values{
		"client_id":     {clientID},
		"refresh_token": {refresh},
		"grant_type":    {"refresh_token"},
	}
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	encodedForm := form.Encode()

	oauthURL := c.OAuthURL
	if oauthURL == "" {
		oauthURL = defaultOAuthTokenURL
	}

	const maxAttempts = 3
	var lastErr error

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			var ge *GoogleAPIError
			var ra time.Duration
			if errors.As(lastErr, &ge) {
				ra = ge.RetryAfter
			}
			wait := jitteredBackoff(attempt-1, ra)
			select {
			case <-ctx.Done():
				return "", nil, ClassifyTransportError("oauth2/token", ctx.Err())
			case <-time.After(wait):
			}
		}

		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, oauthURL, strings.NewReader(encodedForm))
		if err != nil {
			cancel()
			return "", nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := c.httpClient().Do(req)
		if err != nil {
			cancel()
			classified := ClassifyTransportError("oauth2/token", err)
			lastErr = fmt.Errorf("OAuth refresh failed: %w", classified)
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return "", nil, lastErr
		}

		body, readErr := ReadHTTPBodySafe(resp, 1<<20)
		_ = resp.Body.Close()
		cancel()

		if readErr != nil {
			classified := ClassifyTransportError("oauth2/token", readErr)
			lastErr = fmt.Errorf("OAuth refresh read failed: %w", classified)
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return "", nil, lastErr
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			var errPayload struct {
				Error            string `json:"error"`
				ErrorDescription string `json:"error_description"`
			}
			_ = json.Unmarshal(body, &errPayload)
			detail := strings.TrimSpace(errPayload.Error)
			if desc := strings.TrimSpace(errPayload.ErrorDescription); desc != "" {
				if detail != "" {
					detail += ": " + desc
				} else {
					detail = desc
				}
			}
			if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
				errCode := strings.ToLower(strings.TrimSpace(errPayload.Error))
				if errCode == "" || errCode == "invalid_grant" {
					if detail != "" {
						return "", nil, &reauthRequiredError{msg: fmt.Sprintf("OAuth refresh rejected (HTTP %d, %s); re-login required", resp.StatusCode, detail)}
					}
					return "", nil, &reauthRequiredError{msg: fmt.Sprintf("OAuth refresh rejected (HTTP %d); re-login required", resp.StatusCode)}
				}
				return "", nil, fmt.Errorf("OAuth refresh error (HTTP %d, %s)", resp.StatusCode, detail)
			}
			classified := ClassifyGoogleHTTPResponse("oauth2/token", resp.StatusCode, resp.Header, body)
			lastErr = classified
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return "", nil, fmt.Errorf("OAuth refresh HTTP %d: %w", resp.StatusCode, classified)
		}

		var result map[string]any
		if err := json.Unmarshal(body, &result); err != nil {
			return "", nil, fmt.Errorf("invalid OAuth refresh response")
		}
		access := strVal(result, "access_token")
		if access == "" {
			return "", nil, fmt.Errorf("OAuth refresh returned empty access_token")
		}
		return access, result, nil
	}

	return "", nil, lastErr
}

var defaultQuotaHTTPClient = &http.Client{Timeout: 15 * time.Second}

func (c *QuotaClient) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return defaultQuotaHTTPClient
}

func (c *QuotaClient) applyRefreshedFields(inner, result map[string]any, syncRefresh bool) {
	setKey := func(snake, camel, val string) {
		if val == "" {
			return
		}
		_, hasCamel := inner[camel]
		_, hasSnake := inner[snake]
		if hasCamel {
			inner[camel] = val
		}
		if hasSnake || !hasCamel {
			inner[snake] = val
		}
	}
	setKey("access_token", "accessToken", strVal(result, "access_token"))
	if syncRefresh {
		setKey("refresh_token", "refreshToken", strVal(result, "refresh_token"))
	}
	setKey("token_type", "tokenType", strVal(result, "token_type"))
	// Preserve id_token/scope only when already tracked in the store to keep OS keyring payloads compact.
	for _, pair := range [][2]string{{"id_token", "idToken"}, {"scope", "scope"}} {
		_, hasSnake := inner[pair[0]]
		_, hasCamel := inner[pair[1]]
		if hasSnake || hasCamel {
			if v := strVal(result, pair[0]); v != "" {
				if hasCamel {
					inner[pair[1]] = v
				}
				if hasSnake || !hasCamel {
					inner[pair[0]] = v
				}
			}
		}
	}
	if secs, ok := floatVal(result["expires_in"]); ok && secs > 0 && secs <= 365*24*3600 {
		exp := c.now().Add(time.Duration(secs) * time.Second)
		inner["expiry"] = exp.Format(time.RFC3339)
		inner["expiry_date"] = exp.UnixMilli()
	}
}

func writeBackTokenSource(state *LiveState, src tokenSource, decoded map[string]any) bool {
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return false
	}
	reencoded := reencodeTokenPayload(src.raw, encoded)
	switch src.kind {
	case "unified_keyring":
		state.UnifiedKeyring = reencoded
		return true
	case "keyring":
		state.Keyring = reencoded
		return true
	case "file":
		if state.Files != nil {
			state.Files[src.key] = reencoded
			return true
		}
	case "db":
		if state.DBs != nil && state.DBs[src.key] != nil {
			state.DBs[src.key][src.dbField] = reencoded
			return true
		}
	}
	return false
}

// reencodeTokenPayload preserves the original wrapper format (go-keyring-base64,
// double-encoded JSON string, raw base64 JSON, or plain JSON) when writing back
// refreshed credentials.
func reencodeTokenPayload(orig string, payload []byte) string {
	trimmed := strings.TrimSpace(orig)
	if strings.HasPrefix(trimmed, GoKeyringPrefix) {
		return GoKeyringPrefix + base64.StdEncoding.EncodeToString(payload)
	}
	var inner string
	if json.Unmarshal([]byte(trimmed), &inner) == nil && strings.TrimSpace(inner) != "" {
		innerTrimmed := strings.TrimSpace(inner)
		var wrapped string
		switch {
		case strings.HasPrefix(innerTrimmed, GoKeyringPrefix):
			wrapped = GoKeyringPrefix + base64.StdEncoding.EncodeToString(payload)
		case !strings.HasPrefix(innerTrimmed, "{") && isBase64JSONObject(innerTrimmed):
			wrapped = base64.StdEncoding.EncodeToString(payload)
		default:
			wrapped = string(payload)
		}
		if b, err := json.Marshal(wrapped); err == nil {
			return string(b)
		}
	}
	if !strings.HasPrefix(trimmed, "{") && isBase64JSONObject(trimmed) {
		return base64.StdEncoding.EncodeToString(payload)
	}
	return string(payload)
}

func isBase64JSONObject(s string) bool {
	dec, ok := decodeBase64Flexible(s)
	if !ok {
		return false
	}
	var obj map[string]any
	return json.Unmarshal(dec, &obj) == nil && obj != nil
}

func (c *QuotaClient) fetchProjectAndTier(ctx context.Context, access, authMethod string) (string, *QuotaTier, error) {
	info, err := c.cloudPost(ctx, access, authMethod, "loadCodeAssist", map[string]any{
		"metadata": map[string]any{"ideType": "ANTIGRAVITY"},
	})
	if err != nil {
		return "", nil, err
	}
	tier := extractTier(info)
	project := extractProjectID(info["cloudaicompanionProject"])
	if project == "" {
		return "", tier, &GoogleAPIError{
			Code:        ErrCodeRegionRestricted,
			Category:    ErrCategoryEligibility,
			Method:      "loadCodeAssist",
			Message:     "No Code Assist project assigned to account",
			Explanation: "Google returned account metadata without an active cloudaicompanionProject.",
			Suggestion:  "Complete Code Assist onboarding in Antigravity or verify regional eligibility for this account.",
		}
	}
	return project, tier, nil
}

func (c *QuotaClient) cloudPost(ctx context.Context, access, authMethod, method string, payload any) (map[string]any, error) {
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	const maxAttempts = 3
	var lastErr error

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			var ge *GoogleAPIError
			var ra time.Duration
			if errors.As(lastErr, &ge) {
				ra = ge.RetryAfter
			}
			wait := jitteredBackoff(attempt-1, ra)
			select {
			case <-ctx.Done():
				return nil, ClassifyTransportError(method, ctx.Err())
			case <-time.After(wait):
			}
		}

		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		endpoint := c.cloudEndpoint(authMethod) + method
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if reqErr != nil {
			cancel()
			return nil, reqErr
		}
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.cloudUserAgent())

		resp, doErr := c.httpClient().Do(req)
		if doErr != nil {
			cancel()
			classified := ClassifyTransportError(method, doErr)
			lastErr = classified
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return nil, classified
		}

		data, readErr := ReadHTTPBodySafe(resp, 4<<20)
		_ = resp.Body.Close()
		cancel()

		if readErr != nil {
			classified := ClassifyTransportError(method, readErr)
			lastErr = classified
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return nil, classified
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			classified := ClassifyGoogleHTTPResponse(method, resp.StatusCode, resp.Header, data)
			lastErr = classified
			if classified.Retryable && attempt+1 < maxAttempts {
				continue
			}
			return nil, classified
		}

		if isCaptiveHTMLBody(data) {
			return nil, ClassifyGoogleHTTPResponse(method, resp.StatusCode, resp.Header, data)
		}

		var out map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, &GoogleAPIError{
				Code:        ErrCodeMalformedResponse,
				Category:    ErrCategorySchema,
				HTTPStatus:  resp.StatusCode,
				Method:      method,
				Message:     fmt.Sprintf("Invalid JSON response: %v", err),
				Explanation: "Google or an intermediate proxy returned malformed JSON.",
				Suggestion:  "Check proxy/MITM integrity and upstream response encoding.",
			}
		}
		return out, nil
	}

	return nil, lastErr
}

func parseQuotaGroupsFromSummary(summary map[string]any, now time.Time) []QuotaGroup {
	if summary == nil {
		return nil
	}
	rawGroups, _ := summary["groups"].([]any)
	byID := make(map[string]*QuotaGroup)
	var order []string

	for _, rg := range rawGroups {
		gm, ok := rg.(map[string]any)
		if !ok {
			continue
		}
		rawBuckets, _ := gm["buckets"].([]any)
		var groupID string
		var buckets []QuotaBucket
		var unusedFallbacks []QuotaBucket

		for _, rb := range rawBuckets {
			bm, ok := rb.(map[string]any)
			if !ok {
				continue
			}
			id := strings.TrimSpace(strVal(bm, "bucketId"))
			window := strings.ToLower(strings.TrimSpace(strVal(bm, "window")))
			if !quotaWindowRe.MatchString(window) {
				continue
			}
			if disabled, _ := bm["disabled"].(bool); disabled {
				continue
			}
			if groupID == "" {
				groupID = quotaPoolForBucket(id, window)
			}
			frac, hasFrac := floatVal(bm["remainingFraction"])
			resetAt := strings.TrimSpace(strVal(bm, "resetTime"))
			displayName := strings.TrimSpace(strVal(bm, "displayName"))
			if displayName == "" {
				displayName = defaultWindowName(window)
			}

			if resetAt == "" {
				if hasFrac && frac >= 0.99 {
					unusedFallbacks = append(unusedFallbacks, makeQuotaBucket(id, displayName, window, frac, defaultResetForWindow(window, now)))
				}
				continue
			}
			if !hasFrac {
				// Protobuf3 JSON omits 0.0 remainingFraction or sends null on exhausted buckets.
				if rawFrac, exists := bm["remainingFraction"]; exists && rawFrac != nil {
					continue
				}
				frac = 0
			}
			buckets = append(buckets, makeQuotaBucket(id, displayName, window, frac, resetAt))
		}

		if len(buckets) == 0 && len(unusedFallbacks) > 0 {
			buckets = append(buckets, unusedFallbacks...)
		}
		if groupID == "" || len(buckets) == 0 {
			continue
		}
		if existing, exists := byID[groupID]; exists {
			existing.Buckets = append(existing.Buckets, buckets...)
		} else {
			gName := strings.TrimSpace(strVal(gm, "displayName"))
			if gName == "" {
				gName = defaultGroupName(groupID)
			}
			byID[groupID] = &QuotaGroup{
				ID:      groupID,
				Name:    gName,
				Buckets: buckets,
			}
			order = append(order, groupID)
		}
	}

	out := make([]QuotaGroup, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

func mergeModelFallbacks(groups []QuotaGroup, models map[string]any, now time.Time) []QuotaGroup {
	hasGroup := func(id string) bool {
		for _, g := range groups {
			if g.ID == id {
				return true
			}
		}
		return false
	}

	if !hasGroup(poolGemini) {
		if g := geminiGroupFromModels(models, now); g != nil {
			groups = append([]QuotaGroup{*g}, groups...)
		}
	}
	if !hasGroup(poolThirdParty) {
		if g := thirdPartyGroupFromModels(models, now); g != nil {
			groups = append(groups, *g)
		}
	}
	return groups
}

func geminiGroupFromModels(models map[string]any, now time.Time) *QuotaGroup {
	modelMap, _ := models["models"].(map[string]any)
	var (
		found    bool
		fraction float64
		resetAt  time.Time
		resetRaw string
	)
	for id, entry := range modelMap {
		lowerID := strings.ToLower(strings.TrimSpace(id))
		if !strings.HasPrefix(lowerID, "gemini-") || strings.Contains(lowerID, "-argon") || strings.HasSuffix(lowerID, "-disabled") {
			continue
		}
		em, _ := entry.(map[string]any)
		info, _ := em["quotaInfo"].(map[string]any)
		if info == nil {
			continue
		}
		rawReset := strVal(info, "resetTime")
		at, err := time.Parse(time.RFC3339, rawReset)
		if err != nil {
			continue
		}
		val, ok := floatVal(info["remainingFraction"])
		if !ok {
			val = 0
		}
		val = clamp01(val)
		if !found || val < fraction || (val == fraction && at.Before(resetAt)) {
			found, fraction, resetAt, resetRaw = true, val, at, rawReset
		}
	}
	if !found {
		return nil
	}
	window, name := "weekly", "Weekly"
	if resetAt.Sub(now) <= 5*time.Hour+10*time.Minute {
		window, name = "5h", "5-Hour"
	}
	return &QuotaGroup{
		ID:      poolGemini,
		Name:    "Gemini",
		Buckets: []QuotaBucket{makeQuotaBucket("gemini-"+window, name, window, fraction, resetRaw)},
	}
}

func thirdPartyGroupFromModels(models map[string]any, now time.Time) *QuotaGroup {
	modelMap, _ := models["models"].(map[string]any)
	var (
		foundDated  bool
		fraction    float64
		resetAt     time.Time
		resetRaw    string
		hasEntitled bool
	)
	for id, entry := range modelMap {
		lowerID := strings.ToLower(strings.TrimSpace(id))
		if strings.HasSuffix(lowerID, "-disabled") {
			continue
		}
		if !strings.Contains(lowerID, "claude") && !strings.Contains(lowerID, "gpt") {
			continue
		}
		hasEntitled = true
		em, _ := entry.(map[string]any)
		info, _ := em["quotaInfo"].(map[string]any)
		if info == nil {
			continue
		}
		rawReset := strVal(info, "resetTime")
		if at, err := time.Parse(time.RFC3339, rawReset); err == nil {
			val, ok := floatVal(info["remainingFraction"])
			if !ok {
				val = 0
			}
			val = clamp01(val)
			if !foundDated || val < fraction || (val == fraction && at.Before(resetAt)) {
				foundDated, fraction, resetAt, resetRaw = true, val, at, rawReset
			}
		}
	}
	if foundDated {
		window, name := "weekly", "Weekly"
		if resetAt.Sub(now) <= 5*time.Hour+10*time.Minute {
			window, name = "5h", "5-Hour"
		}
		return &QuotaGroup{
			ID:      poolThirdParty,
			Name:    "Claude & GPT",
			Buckets: []QuotaBucket{makeQuotaBucket("3p-"+window, name, window, fraction, resetRaw)},
		}
	}
	if !hasEntitled {
		return nil
	}
	b := makeQuotaBucket("3p-weekly", "Weekly", "weekly", 1.0, defaultResetForWindow("weekly", now))
	b.Synthetic = true
	return &QuotaGroup{
		ID:      poolThirdParty,
		Name:    "Claude & GPT",
		Buckets: []QuotaBucket{b},
	}
}

func makeQuotaBucket(id, name, window string, fraction float64, resetAt string) QuotaBucket {
	f := clamp01(fraction)
	return QuotaBucket{
		ID:                id,
		Name:              name,
		Window:            window,
		RemainingFraction: f,
		RemainingPercent:  int(math.Round(f * 100)),
		ResetAt:           resetAt,
	}
}

func quotaPoolForBucket(id, window string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	window = strings.ToLower(strings.TrimSpace(window))
	switch {
	case strings.HasPrefix(id, "gemini-argon-"):
		return poolArgon
	case strings.HasPrefix(id, "gemini-"):
		return poolGemini
	case strings.HasPrefix(id, "3p-"):
		return poolThirdParty
	}
	name := strings.TrimSuffix(id, "-"+window)
	name = strings.NewReplacer("-", "_", ".", "_").Replace(name)
	if !quotaIDRe.MatchString(name) {
		return ""
	}
	return name
}

func defaultWindowName(window string) string {
	switch strings.ToLower(window) {
	case "5h":
		return "5-Hour"
	case "weekly":
		return "Weekly"
	default:
		return window
	}
}

func defaultGroupName(id string) string {
	switch id {
	case poolGemini:
		return "Gemini"
	case poolThirdParty:
		return "Claude & GPT"
	case poolArgon:
		return "Argon"
	default:
		return id
	}
}

func defaultResetForWindow(window string, now time.Time) string {
	switch strings.ToLower(strings.TrimSpace(window)) {
	case "5h":
		return now.Add(5 * time.Hour).Format(time.RFC3339)
	case "weekly":
		return now.Add(7 * 24 * time.Hour).Format(time.RFC3339)
	default:
		return now.Add(24 * time.Hour).Format(time.RFC3339)
	}
}

func extractProjectID(raw any) string {
	if s, ok := raw.(string); ok {
		return strings.TrimSpace(s)
	}
	if m, ok := raw.(map[string]any); ok {
		return strings.TrimSpace(strVal(m, "id"))
	}
	return ""
}

func extractTier(info map[string]any) *QuotaTier {
	var rawTier map[string]any
	var paid bool
	if pt, ok := info["paidTier"].(map[string]any); ok && strVal(pt, "id") != "" {
		rawTier = pt
		paid = true
	} else if ct, ok := info["currentTier"].(map[string]any); ok && strVal(ct, "id") != "" {
		rawTier = ct
		id := strings.ToLower(strVal(ct, "id"))
		paid = id != "" && id != "free-tier" && id != "legacy-tier"
	}
	if rawTier == nil {
		return nil
	}
	id := strings.TrimSpace(strVal(rawTier, "id"))
	name := tierDisplayNames[id]
	if name == "" {
		name = strings.TrimSpace(strVal(rawTier, "name"))
	}
	if name == "" {
		name = id
	}
	return &QuotaTier{
		ID:   id,
		Name: name,
		Paid: paid,
	}
}

func detectOAuthClientID(decoded, inner map[string]any) string {
	for _, m := range []map[string]any{inner, decoded} {
		if id := strVal(m, "client_id", "clientId", "oauth_client_id"); id != "" {
			return id
		}
	}
	return envOAuthClientID(detectAuthMethod(decoded, inner))
}

func detectOAuthClientSecret(decoded, inner map[string]any) string {
	for _, m := range []map[string]any{inner, decoded} {
		if s := strVal(m, "client_secret", "clientSecret", "oauth_client_secret"); s != "" {
			return s
		}
	}
	return envOAuthClientSecret(detectAuthMethod(decoded, inner))
}

func detectAuthMethod(decoded, inner map[string]any) string {
	for _, m := range []map[string]any{inner, decoded} {
		if v := strings.ToLower(strings.TrimSpace(strVal(m, "auth_method", "authMethod"))); v != "" {
			return v
		}
	}
	return ""
}

func parseTokenExpiry(inner map[string]any) (time.Time, bool) {
	if exp := strVal(inner, "expiry", "expires_at", "expiresAt"); exp != "" {
		if t, err := time.Parse(time.RFC3339Nano, exp); err == nil {
			return t.UTC(), true
		}
	}
	for _, k := range []string{"expiry_date", "expiryDate"} {
		if raw, ok := floatVal(inner[k]); ok && raw > 0 {
			if raw < 1e12 {
				return time.Unix(int64(raw), 0).UTC(), true
			}
			return time.UnixMilli(int64(raw)).UTC(), true
		}
	}
	return time.Time{}, false
}

func strVal(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func floatVal(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(x), "%f", &f); err == nil {
			return f, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
