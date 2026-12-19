package config

// Build-time and default application metadata.
var (
	Version           = "2.0.0-dev"
	Commit            = "none"
	DefaultRepo       = "JDexMoment/GeminiConnect"
	ReleasePublicKeys = "xido6+c1HoVCGzMNEN3Dpay61X3mEYrJZE0wR2+rU1g=" // Comma-separated trusted base64 Ed25519 public keys
)

const (
	// DefaultPort is the primary local proxy listen port.
	DefaultPort = 8899
)

// FallbackPorts are tried in order if DefaultPort is unavailable.
var FallbackPorts = []int{8900, 8901, 8902, 8903, 8904, 8905, 8906, 8907, 8908, 8909}
