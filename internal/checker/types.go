package checker

import "time"

const (
	// ReachURL is the lightweight Gemini API endpoint used to verify Google reachability.
	ReachURL = "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1&key=x"
	// FreeConfigRepo is the default community config repository.
	FreeConfigRepo = "0xRadikal/Free-v2ray-Configs"
)

// ProbeEndpoint defines an Antigravity service probe URL, method, body, and expected HTTP status.
type ProbeEndpoint struct {
	Name           string
	Method         string
	URL            string
	Body           string
	ExpectedStatus int
}

// AntigravityProbes lists the 4 endpoints probed by ProbeAntigravity.
var AntigravityProbes = []ProbeEndpoint{
	{Name: "cloudcode-pa", Method: "POST", URL: "https://cloudcode-pa.googleapis.com/v1internal:loadCodeAssist", Body: "{}", ExpectedStatus: 401},
	{Name: "daily-cloudcode-pa", Method: "POST", URL: "https://daily-cloudcode-pa.googleapis.com/v1internal:loadCodeAssist", Body: "{}", ExpectedStatus: 401},
	{Name: "daily-sandbox", Method: "POST", URL: "https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:loadCodeAssist", Body: "{}", ExpectedStatus: 401},
	{Name: "ag-updater", Method: "GET", URL: "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/", ExpectedStatus: 200},
}

// AntigravitySupportHosts lists auxiliary Antigravity backend endpoints routed alongside CloudCode.
var AntigravitySupportHosts = []string{
	"aicode.googleapis.com",
}

// GeminiAndAIStudioHosts lists Gemini Web, Gemini Desktop, AI Studio, NotebookLM,
// Jules, DeepMind, and supporting Google font hosts required for full regional bypass routing.
var GeminiAndAIStudioHosts = []string{
	"gemini.google.com",
	"gemini.google",
	"gemini.gstatic.com",
	"fonts.gstatic.com",
	"bard.google.com",
	"generativeai.google",
	"aistudio.google.com",
	"ai.studio",
	"ai.google.dev",
	"makersuite.google.com",
	"alkalimakersuite-pa.clients6.google.com",
	"aisandbox-pa.googleapis.com",
	"waa-pa.clients6.google.com",
	"generativelanguage.googleapis.com",
	"notebooklm.google.com",
	"notebooklm.google",
	"jules.google.com",
	"jules.google",
	"deepmind.com",
	"deepmind.google",
	"aiplatform.googleapis.com",
	"s-aiplatform.googleapis.com",
	"ogads-pa.clients6.google.com",
	"signaler-pa.clients6.google.com",
	"geminiweb-pa.clients6.google.com",
}

// UnsupportedCountries are ISO-3166-1 alpha-2 codes where Antigravity/Gemini is restricted.
var UnsupportedCountries = map[string]bool{
	"IR": true, "CU": true, "KP": true, "SY": true,
	"RU": true, "BY": true, "CN": true, "HK": true, "MO": true,
}

// DatacenterHints are lowercase org/ISP substrings that indicate a datacenter IP.
var DatacenterHints = []string{
	"amazon", "aws", "google", "gcp", "microsoft", "azure",
	"digitalocean", "linode", "vultr", "hetzner", "ovh", "oracle",
	"alibaba", "tencent", "cloudflare", "leaseweb", "choopa",
	"contabo", "scaleway", "upcloud",
}

// PrivateCIDRs are local/private IP ranges routed directly in managed Xray configs.
var PrivateCIDRs = []string{
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"127.0.0.0/8", "169.254.0.0/16",
	"::1/128", "fc00::/7", "fe80::/10",
}

// FreeSources maps named subscription presets to raw GitHub / jsDelivr URLs.
var FreeSources = map[string][]string{
	"default": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/top100.txt",
		"https://cdn.jsdelivr.net/gh/" + FreeConfigRepo + "@main/top100.txt",
	},
	"top100": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/top100.txt",
		"https://cdn.jsdelivr.net/gh/" + FreeConfigRepo + "@main/top100.txt",
	},
	"verified": freePresetURLs("verified"),
	"fast":     freePresetURLs("fast"),
	"secure":   freePresetURLs("secure"),
	"all":      freePresetURLs("all"),
	"heavy":    freePresetURLs("heavy"),
	"vless": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/Splitted-By-Protocol/vless.txt",
	},
	"vmess": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/Splitted-By-Protocol/vmess.txt",
	},
	"trojan": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/Splitted-By-Protocol/trojan.txt",
	},
	"ss": {
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/Splitted-By-Protocol/ss.txt",
	},
}

func freePresetURLs(name string) []string {
	return []string{
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/" + name + "/configs.txt",
		"https://cdn.jsdelivr.net/gh/" + FreeConfigRepo + "@main/" + name + "/configs.txt",
		"https://raw.githubusercontent.com/" + FreeConfigRepo + "/main/" + name + "/configs_base64.txt",
	}
}

// DefaultFinalmask is the default Xray TCP TLS-Hello fragmentation mask.
var DefaultFinalmask = map[string]any{
	"tcp": []any{
		map[string]any{
			"type": "fragment",
			"settings": map[string]any{
				"packets": "tlshello",
				"length":  "10-20",
				"delay":   "10-20",
			},
		},
	},
}

// DefaultCipherSuites lists modern TLS cipher suites for anti-DPI profiles.
const DefaultCipherSuites = "TLS_AES_128_GCM_SHA256:TLS_CHACHA20_POLY1305_SHA256:TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256:TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"

// AntiDpiProfile configures TLS fingerprint, ALPN, and fragmentation overrides.
type AntiDpiProfile struct {
	Fingerprint  string         `json:"fingerprint,omitempty"`
	ALPN         []string       `json:"alpn,omitempty"`
	CipherSuites string         `json:"cipherSuites,omitempty"`
	Finalmask    map[string]any `json:"finalmask,omitempty"`
}

// GeoInfo holds IP geolocation and restriction metadata.
type GeoInfo struct {
	IP           string `json:"ip,omitempty"`
	Country      string `json:"country,omitempty"`
	CountryCode  string `json:"country_code,omitempty"`
	Org          string `json:"org,omitempty"`
	IsDatacenter bool   `json:"is_datacenter"`
	IsIPv6       bool   `json:"is_ipv6"`
	IsRestricted bool   `json:"is_restricted"`
}

// SpeedResult holds download speed test metrics.
type SpeedResult struct {
	OK        bool    `json:"ok"`
	SpeedKbps float64 `json:"speed_kbps"`
	TTFBMs    int64   `json:"ttfb_ms"`
	ElapsedMs int64   `json:"elapsed_ms"`
	Bytes     int64   `json:"bytes"`
	Err       string  `json:"err,omitempty"`
}

// ProbeDetail captures per-endpoint diagnostic metadata for an Antigravity probe.
type ProbeDetail struct {
	Status      int    `json:"status"`
	Expected    int    `json:"expected"`
	OK          bool   `json:"ok"`
	LatencyMs   int64  `json:"latency_ms,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Reason      string `json:"reason,omitempty"`
	BodySnippet string `json:"body_snippet,omitempty"`
	Err         string `json:"err,omitempty"`
}

// ConfigResult represents the check outcome for a single proxy/link/clean-IP entry.
type ConfigResult struct {
	Index          int                    `json:"index"`
	Name           string                 `json:"name"`
	Protocol       string                 `json:"protocol"`
	Link           string                 `json:"link"`
	Status         string                 `json:"status"` // ok, reachable, blocked, error
	LatencyMs      int64                  `json:"latency_ms"`
	ReachStatus    int                    `json:"reach_status,omitempty"`
	ProbeResults   map[string]int         `json:"probe_results,omitempty"`
	ProbeDetails   map[string]ProbeDetail `json:"probe_details,omitempty"`
	Geo            *GeoInfo               `json:"geo,omitempty"`
	Speed          *SpeedResult           `json:"speed,omitempty"`
	BrowserVerdict string                 `json:"browser_verdict,omitempty"`
	Err            string                 `json:"err,omitempty"`
}

// BaseConfig holds a parsed base/entry configuration for chained or clean-IP scans.
type BaseConfig struct {
	Label     string
	Outbounds []map[string]any
}

// ProgressFunc is called as scan items complete.
type ProgressFunc func(done, total int, res ConfigResult)

// ScanOptions configures ScanConfigs execution.
type ScanOptions struct {
	BaseText           string
	Profile            *AntiDpiProfile
	XrayBin            string
	Concurrency        int
	BrowserConcurrency int
	Timeout            time.Duration
	MaxOK              int
	CheckBrowser       bool
	CheckSpeed         bool
	Shuffle            bool
	AllowBareIPs       bool
	Probes             *ProbeConfig
	OnProgress         ProgressFunc
}
