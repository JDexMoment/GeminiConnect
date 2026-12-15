package launcher

import (
	"regexp"
	"strings"
)

var lsSafetyJSONRE = regexp.MustCompile(`"(?:finish|block)reason"\s*:\s*"(?:safety|prohibited_content|blocklist)"`)
var lsSafetyKeyRE = regexp.MustCompile(`"(?:finish|block)reason"\s*:\s*$`)
var lsSafetyValueRE = regexp.MustCompile(`^\s*"(?:safety|prohibited_content|blocklist)"`)
var lsLogRecordPrefixRE = regexp.MustCompile(`^[iwef]\d{4}\s+\d{2}:\d{2}:\d{2}`)

var lsSafetyMarkers = []string{
	"blocked by content safety filters",
	"flagged as potentially unsafe",
	"finish_reason_prohibited_content",
	"finish_reason_generated_content_safety",
	"finish_reason_generated_content_prohibited",
	"finish_reason_generated_audio_safety",
	"finish_reason_generated_image_safety",
	"finish_reason_generated_video_safety",
	"finish_reason_generated_content_blocklist",
	"finish_reason_blocklist",
	"finish_reason_input_minor_safety",
	"finish_reason_output_minor_safety",
	"finish_reason_input_identifiable_person_safety",
	"finish_reason_input_speech_safety",
	"finish_reason_output_audio_safety",
	"finish_reason_image_prohibited_input_content",
	"finish_reason_image_recitation",
	"granular_finish_reason_blocklist",
	"granular_finish_reason_recitation",
}

var lsUnsupportedLocationMarkers = []string{
	"unsupported_location",
	"user location is not supported",
	"location is not supported",
	"region is not supported",
	"your location is not eligible for this service",
}

func containsAnyFold(lower string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(lower, n) {
			return true
		}
	}
	return false
}

func hasSafetyMarker(lower string) bool {
	if containsAnyFold(lower, lsSafetyMarkers) {
		return true
	}
	return strings.Contains(lower, "reason") && lsSafetyJSONRE.MatchString(lower)
}

type lsBackendMeta struct {
	summary    string
	suggestion string
}

var lsBackendIssueCatalog = map[string]lsBackendMeta{
	"GOOGLE_SAFETY_FILTER": {
		summary:    "Google content safety filter blocked the response (not a proxy/VPN issue)",
		suggestion: "The request reached Google successfully. Rephrase the prompt or adjust safety-triggering input.",
	},
	"GOOGLE_QUOTA_429": {
		summary:    "Google reported quota or rate limit exhaustion (429 RESOURCE_EXHAUSTED)",
		suggestion: "Wait for quota reset or switch to another active account.",
	},
	"GOOGLE_OVERLOAD_503": {
		summary:    "Google reported temporary model capacity overload (503 UNAVAILABLE)",
		suggestion: "The request reached Google; retry shortly or pick another model.",
	},
	"GOOGLE_NOT_FOUND_404": {
		summary:    "Google returned transient NOT_FOUND (code 404) for the requested entity/model",
		suggestion: "The request reached Google; retry the prompt or switch to another model.",
	},
	"GOOGLE_INTERNAL_500": {
		summary:    "Google returned an internal backend error (500 INTERNAL)",
		suggestion: "This is a temporary Google server-side error; retry shortly.",
	},
}

// AnalyzeAntigravityLSLog inspects recent language_server.log lines for auth, region,
// Windows WFP 10013, Google backend status, and restart issues.
func AnalyzeAntigravityLSLog(lines []string) LSLogSummary {
	var out LSLogSummary
	if len(lines) == 0 {
		out.Summary = "No recent language_server.log entries"
		return out
	}
	out.Found = true
	var (
		notLoggedInLine, unauthorizedLine, modelNotFoundLine string
		locationLine, accountLocLine, socket10013Line        string
		webChannelLine, lastBackendIssue, lastBackendLine    string
		pendingAccountLines, pendingLocationLines            int
		unsupportedDuringPending, pendingSafetyKey           bool
	)

	const (
		indivAccountMarker     = "your current account is not eligible for gemini code assist for individuals"
		acctLocMarker          = "not currently available in your location"
		maxPendingAccountLines = 4
	)

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		lower := strings.ToLower(line)
		if lsLogRecordPrefixRE.MatchString(lower) {
			pendingAccountLines = 0
			pendingLocationLines = 0
			unsupportedDuringPending = false
			pendingSafetyKey = false
		}
		hasIndiv := strings.Contains(lower, indivAccountMarker)
		hasAcctLoc := strings.Contains(lower, acctLocMarker)

		switch {
		case hasIndiv && hasAcctLoc:
			out.AccountLocationRestricted = true
			accountLocLine = line
			pendingAccountLines = 0
			pendingLocationLines = 0
			unsupportedDuringPending = false
		case pendingAccountLines > 0 && hasAcctLoc:
			out.AccountLocationRestricted = true
			accountLocLine = line
			pendingAccountLines = 0
			pendingLocationLines = 0
			if unsupportedDuringPending {
				out.UnsupportedLocation = false
				locationLine = ""
				unsupportedDuringPending = false
			}
		case hasIndiv:
			pendingAccountLines = maxPendingAccountLines
			unsupportedDuringPending = pendingLocationLines > 0
			pendingLocationLines = 0
		default:
			if line != "" && pendingAccountLines > 0 {
				pendingAccountLines--
				if pendingAccountLines == 0 {
					unsupportedDuringPending = false
				}
			}
			if line != "" && pendingLocationLines > 0 {
				pendingLocationLines--
			}
		}

		// Reset transient backend/location errors when a request completes, before
		// inspecting markers on this line (e.g., a streamed response with finishReason=SAFETY).
		if strings.Contains(lower, "streamgeneratecontent") && strings.Contains(lower, "responseid:") {
			out.UnsupportedLocation = false
			out.AccountLocationRestricted = false
			out.NotFound404 = false
			out.SafetyFiltered = false
			out.Overloaded503 = false
			out.Quota429 = false
			out.ServerError500 = false
			pendingAccountLines = 0
			pendingLocationLines = 0
			unsupportedDuringPending = false
			locationLine, accountLocLine, modelNotFoundLine = "", "", ""
			lastBackendIssue, lastBackendLine = "", ""
		}

		switch {
		case strings.Contains(lower, "you are not logged into antigravity") ||
			strings.Contains(lower, "[auth-status] rpc=has_auth_token has_token=false"):
			out.NotLoggedIn = true
			notLoggedInLine = line
		case strings.Contains(lower, "auth succeeded, refreshing features and managers") ||
			(strings.Contains(lower, "[auth-login]") && strings.Contains(lower, "outcome=success")):
			out.NotLoggedIn = false
			out.Unauthorized401 = false
			out.AccountLocationRestricted = false
			pendingAccountLines = 0
			pendingLocationLines = 0
			unsupportedDuringPending = false
			notLoggedInLine, unauthorizedLine, modelNotFoundLine, accountLocLine = "", "", "", ""
		case strings.Contains(lower, "unknown model key") && strings.Contains(lower, "model not found"):
			modelNotFoundLine = line
		case !(hasIndiv && hasAcctLoc) && !(pendingAccountLines > 0 && hasAcctLoc) && containsAnyFold(lower, lsUnsupportedLocationMarkers):
			if !out.UnsupportedLocation {
				if pendingAccountLines > 0 {
					unsupportedDuringPending = true
				} else {
					pendingLocationLines = maxPendingAccountLines
				}
			}
			out.UnsupportedLocation = true
			locationLine = line
		case !strings.Contains(lower, "proxyconnect") &&
			strings.Contains(lower, "dial tcp ") &&
			(strings.Contains(lower, "forbidden by its access permissions") ||
				(strings.Contains(lower, "connectex:") && strings.Contains(lower, "10013"))):
			out.SocketBlocked10013 = true
			socket10013Line = line
		case strings.Contains(lower, "invalid_grant") ||
			strings.Contains(lower, "unauthenticated (code 401)") ||
			strings.Contains(lower, "http 401") ||
			strings.Contains(lower, "status 401"):
			out.Unauthorized401 = true
			unauthorizedLine = line
		case strings.Contains(lower, "webchannel: xmlhttp bad status 0") ||
			strings.Contains(lower, "webchannel error callback triggered") ||
			strings.Contains(lower, "unhealthy webchannel disconnect"):
			out.WebChannelDrops++
			out.WebChannelUnrecovered++
			out.WebChannelReconnected = false
			webChannelLine = line
		case strings.Contains(lower, "connection status: connected"):
			out.WebChannelUnrecovered = 0
			out.WebChannelReconnected = true
		case hasSafetyMarker(lower) || (pendingSafetyKey && lsSafetyValueRE.MatchString(lower)):
			out.SafetyFiltered = true
			lastBackendIssue = "GOOGLE_SAFETY_FILTER"
			lastBackendLine = line
			pendingSafetyKey = false
		case lsSafetyKeyRE.MatchString(lower):
			pendingSafetyKey = true
		case strings.Contains(lower, "resource_exhausted (code 429)"):
			out.Quota429 = true
			lastBackendIssue = "GOOGLE_QUOTA_429"
			lastBackendLine = line
		case strings.Contains(lower, "unavailable (code 503)") || strings.Contains(lower, "experiencing high traffic"):
			out.Overloaded503 = true
			lastBackendIssue = "GOOGLE_OVERLOAD_503"
			lastBackendLine = line
		case strings.Contains(lower, "not_found (code 404)"):
			out.NotFound404 = true
			lastBackendIssue = "GOOGLE_NOT_FOUND_404"
			lastBackendLine = line
		case strings.Contains(lower, "internal (code 500)"):
			out.ServerError500 = true
			lastBackendIssue = "GOOGLE_INTERNAL_500"
			lastBackendLine = line
		case strings.Contains(lower, "shutting down language server"):
			out.RestartCount++
		}
		if line != "" && !lsSafetyKeyRE.MatchString(lower) {
			pendingSafetyKey = false
		}
	}

	switch {
	case out.AccountLocationRestricted:
		out.IssueCode = "ACCOUNT_LOCATION_RESTRICTED"
		out.LastErrorLine = accountLocLine
		out.Summary = "Google rejected sign-in for this personal account in the current region"
		out.Suggestion = "Use an eligible Google account or switch to a supported VPN region and sign in again."
	case out.UnsupportedLocation:
		out.IssueCode = "UNSUPPORTED_LOCATION"
		out.LastErrorLine = locationLine
		out.Summary = "Antigravity language_server reported UNSUPPORTED_LOCATION"
		out.Suggestion = "Switch to a supported VPN node and ensure Antigravity is launched through AgyConnect's MITM proxy."
	case out.SocketBlocked10013:
		out.IssueCode = "SOCKET_ACCESS_DENIED"
		out.LastErrorLine = socket10013Line
		out.Summary = "Windows WFP/firewall blocked direct outbound socket (error 10013)"
		out.Suggestion = "Check Windows Firewall or conflicting VPN/security software, and route Antigravity via AgyConnect."
	case out.NotLoggedIn:
		out.IssueCode = "AUTH_NOT_LOGGED_IN"
		out.LastErrorLine = notLoggedInLine
		out.Summary = "Antigravity's language server reported that it had no active sign-in token"
		if modelNotFoundLine != "" {
			out.Summary += ". An agent request also referenced an unavailable model."
		}
		out.Suggestion = "Sign in through Antigravity and retry with a model available for that account."
	case out.Unauthorized401:
		out.IssueCode = "AUTH_INVALID_OR_EXPIRED"
		out.LastErrorLine = unauthorizedLine
		out.Summary = "Antigravity language_server received 401 / invalid_grant auth errors"
		out.Suggestion = "Sign in again through Antigravity to validate the session."
	case modelNotFoundLine != "":
		out.IssueCode = "MODEL_NOT_FOUND"
		out.LastErrorLine = modelNotFoundLine
		out.Summary = "Antigravity's language server could not resolve the selected model"
		out.Suggestion = "Select an available model in Antigravity and retry."
	case out.WebChannelUnrecovered > 0:
		out.IssueCode = "WEBCHANNEL_DISCONNECT"
		out.LastErrorLine = webChannelLine
		out.Summary = "Antigravity WebChannel stream dropped (XMLHTTP Bad status 0)"
		out.Suggestion = "Usually caused by VPN/TUN connection drops (e.g. NordVPN) or a stale session; switch/refresh account or check VPN stability."
	case lastBackendIssue != "":
		meta := lsBackendIssueCatalog[lastBackendIssue]
		out.IssueCode = lastBackendIssue
		out.LastErrorLine = lastBackendLine
		out.Summary = meta.summary
		out.Suggestion = meta.suggestion
	default:
		out.Summary = "No critical errors detected in recent language_server.log"
	}
	return out
}
