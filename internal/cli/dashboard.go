package cli

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/api"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/sysproxy"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
)

const (
	ansiReset   = "\x1b[0m"
	ansiBold    = "\x1b[1m"
	ansiDim     = "\x1b[38;5;244m"
	ansiBorder  = "\x1b[38;5;239m"
	ansiCyan    = "\x1b[38;5;39m"
	ansiViolet  = "\x1b[38;5;141m"
	ansiGreen   = "\x1b[38;5;42m"
	ansiAmber   = "\x1b[38;5;214m"
	ansiRed     = "\x1b[38;5;203m"
	ansiWhite   = "\x1b[1;97m"
	ansiAltOn   = "\x1b[?1049h\x1b[?25l"
	ansiAltOff  = "\x1b[?25h\x1b[?1049l"
	ansiHomeClr = "\x1b[H\x1b[2J"

	dashInnerWidth = 70
)

type dashboardState struct {
	Version      string
	WebURL       string
	WebPort      string
	ProxyPort    int
	ProxyHealthy bool
	SysProxyOn   bool
	VPNStatus    string
	VPNServer    string
	VPNProtocol  string
	AccountEmail string
	AccountName  string
	AccountQuota string
	SignedIn     bool
	Uptime       time.Duration
	Notice       string
	NoticeKind   string // "ok", "warn", "err", ""
}

func runTerminalDashboard(
	ctx context.Context,
	paths *config.Paths,
	preferredPort int,
	uiURL string,
	shutdownCh <-chan struct{},
	mgr *accounts.Manager,
) {
	startedAt := time.Now()
	restoreTTY, rawOK := enableRawTTY()
	if !rawOK {
		printPlainBanner(uiURL, preferredPort, paths)
		select {
		case <-ctx.Done():
		case <-shutdownCh:
		}
		return
	}
	defer restoreTTY()

	fmt.Print(ansiAltOn)
	defer fmt.Print(ansiAltOff)

	notice := "Browser opened · Press [O] anytime if you closed the tab"
	noticeKind := "ok"
	if err := api.OpenBrowser(uiURL); err != nil {
		notice = fmt.Sprintf("Could not auto-open browser: %v", err)
		noticeKind = "warn"
	}

	done := make(chan struct{})
	defer close(done)

	keyCh := make(chan byte, 16)
	go readKeyLoop(keyCh, done)

	snapCh := make(chan dashboardState, 1)
	refreshReq := make(chan struct{}, 1)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		sendSnap := func() {
			st := collectDashboardState(paths, preferredPort, uiURL, startedAt, mgr)
			select {
			case snapCh <- st:
			default:
				select {
				case <-snapCh:
				default:
				}
				select {
				case snapCh <- st:
				case <-done:
				}
			}
		}
		sendSnap()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				sendSnap()
			case <-refreshReq:
				sendSnap()
			}
		}
	}()

	lastSt := dashboardState{
		Version: config.Version,
		WebURL:  uiURL,
		WebPort: extractPort(uiURL),
	}
	render := func() {
		st := lastSt
		st.Uptime = time.Since(startedAt)
		st.Notice = notice
		st.NoticeKind = noticeKind
		fmt.Print(ansiHomeClr)
		fmt.Print(renderDashboard(st))
	}

	render()

	for {
		select {
		case <-ctx.Done():
			return
		case <-shutdownCh:
			return
		case st := <-snapCh:
			lastSt = st
			render()
		case b := <-keyCh:
			switch b {
			case 'o', 'O', '\r', '\n':
				if err := api.OpenBrowser(uiURL); err != nil {
					notice = fmt.Sprintf("Failed to open browser: %v", err)
					noticeKind = "err"
				} else {
					notice = "Opened Web UI in your default browser"
					noticeKind = "ok"
				}
				render()
			case 'c', 'C':
				if err := copyToClipboard(uiURL); err != nil {
					notice = fmt.Sprintf("Clipboard unavailable (%v)", err)
					noticeKind = "warn"
				} else {
					notice = "Copied Web UI URL to clipboard"
					noticeKind = "ok"
				}
				render()
			case 'p', 'P':
				port := launcher.FindHealthyPort(preferredPort, paths, true)
				if port <= 0 {
					notice = "Proxy is not running right now"
					noticeKind = "warn"
				} else {
					addr := fmt.Sprintf("http://127.0.0.1:%d", port)
					if err := copyToClipboard(addr); err != nil {
						notice = fmt.Sprintf("Clipboard unavailable (%v)", err)
						noticeKind = "warn"
					} else {
						notice = fmt.Sprintf("Copied %s to clipboard", addr)
						noticeKind = "ok"
					}
				}
				render()
			case 'r', 'R':
				notice = "Status refreshed"
				noticeKind = "ok"
				select {
				case refreshReq <- struct{}{}:
				default:
				}
				render()
			case 'q', 'Q', 0x03:
				return
			}
		}
	}
}

type escKeyFilter struct {
	state int // 0=normal, 1=after ESC, 2=CSI (\x1b[...), 3=SS3 (\x1bO.)
	csiN  int
}

func (f *escKeyFilter) feed(b byte) (byte, bool) {
	switch f.state {
	case 0:
		if b == 0x1b {
			f.state = 1
			f.csiN = 0
			return 0, false
		}
		return b, true
	case 1:
		switch b {
		case '[':
			f.state = 2
			f.csiN = 0
			return 0, false
		case 'O':
			f.state = 3
			return 0, false
		case 0x1b:
			return 0, false
		default:
			f.state = 0
			return 0, false
		}
	case 2:
		f.csiN++
		if (b >= 0x40 && b <= 0x7e) || f.csiN >= 16 {
			f.state = 0
		}
		return 0, false
	case 3:
		f.state = 0
		return 0, false
	default:
		f.state = 0
		return 0, false
	}
}

func readKeyLoop(ch chan<- byte, done <-chan struct{}) {
	var buf [1]byte
	var filter escKeyFilter
	for {
		n, err := os.Stdin.Read(buf[:])
		if n > 0 {
			if key, ok := filter.feed(buf[0]); ok {
				select {
				case ch <- key:
				case <-done:
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func collectDashboardState(paths *config.Paths, preferredPort int, uiURL string, startedAt time.Time, mgr *accounts.Manager) dashboardState {
	port := launcher.FindHealthyPort(preferredPort, paths, true)
	sysSt := sysproxy.Status(paths, port)
	vpnRT, _ := vpn.LoadVPNRuntime(paths)
	vpnProto := ""
	if vpnState, err := vpn.LoadVPNState(paths); err == nil && vpnRT.ActiveIndex >= 0 && vpnRT.ActiveIndex < len(vpnState.Servers) {
		vpnProto = vpnState.Servers[vpnRT.ActiveIndex].Protocol
	}

	st := dashboardState{
		Version:      config.Version,
		WebURL:       uiURL,
		WebPort:      extractPort(uiURL),
		ProxyPort:    port,
		ProxyHealthy: port > 0,
		SysProxyOn:   sysSt.Enabled && sysSt.Active,
		VPNStatus:    vpnRT.Status,
		VPNServer:    vpnRT.ServerName,
		VPNProtocol:  vpnProto,
		Uptime:       time.Since(startedAt),
	}

	if mgr != nil {
		qCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		qClient := newQuotaClientForPaths(paths)
		active, _, qErr := mgr.RefreshStaleQuotas(qCtx, qClient, 60*time.Second)
		cancel()
		if qClient.HTTP != nil {
			qClient.HTTP.CloseIdleConnections()
		}
		if qErr != nil {
			active, _, qErr = mgr.ListAccounts()
		}
		if qErr == nil && active.SignedIn {
			st.SignedIn = true
			st.AccountEmail = active.Email
			st.AccountName = active.ProfileName
			st.AccountQuota = formatCompactQuota(active.Quota)
		}
	}
	return st
}

func renderDashboard(st dashboardState) string {
	var b strings.Builder
	w := dashInnerWidth

	topBorder := ansiBorder + "  ╭" + strings.Repeat("─", w) + "╮" + ansiReset
	divBorder := ansiBorder + "  ├" + strings.Repeat("─", w) + "┤" + ansiReset
	botBorder := ansiBorder + "  ╰" + strings.Repeat("─", w) + "╯" + ansiReset

	line := func(plainLen int, content string) {
		pad := w - plainLen
		if pad < 0 {
			pad = 0
		}
		b.WriteString(ansiBorder + "  │" + ansiReset)
		b.WriteString(content)
		b.WriteString(strings.Repeat(" ", pad))
		b.WriteString(ansiBorder + "│" + ansiReset + "\n")
	}

	b.WriteString("\n")
	b.WriteString(topBorder + "\n")

	// Header bar
	ver := st.Version
	if ver == "" {
		ver = "dev"
	}
	uptimeStr := formatDuration(st.Uptime)
	leftPlain := fmt.Sprintf("  ⚡ AgyConnect  %s", ver)
	rightPlain := fmt.Sprintf("● ONLINE  ⏱ %s  ", uptimeStr)
	gap := w - displayWidth(leftPlain) - displayWidth(rightPlain)
	if gap < 1 {
		gap = 1
	}
	header := fmt.Sprintf("  %s⚡ AgyConnect%s  %s%s%s%s%s● ONLINE%s  %s⏱ %s%s  ",
		ansiWhite, ansiReset,
		ansiViolet, ver, ansiReset,
		strings.Repeat(" ", gap),
		ansiGreen, ansiReset,
		ansiDim, uptimeStr, ansiReset,
	)
	line(displayWidth(leftPlain)+gap+displayWidth(rightPlain), header)

	// Endpoints section
	b.WriteString(divBorder + "\n")
	sec1 := "  ENDPOINTS"
	line(displayWidth(sec1), "  "+ansiCyan+ansiBold+"ENDPOINTS"+ansiReset)

	webPortBadge := "     "
	if st.WebPort != "" {
		webPortBadge = ":" + st.WebPort
	}
	maxURL := w - 21
	dispURL := truncatePlain(st.WebURL, maxURL)
	webPlain := fmt.Sprintf("    Web UI   %-6s  %s", webPortBadge, dispURL)
	webStyled := fmt.Sprintf("    %sWeb UI%s   %s%-6s%s  %s%s%s",
		ansiDim, ansiReset,
		ansiCyan+ansiBold, webPortBadge, ansiReset,
		ansiWhite, dispURL, ansiReset,
	)
	line(displayWidth(webPlain), webStyled)

	var proxyPlain, proxyStyled string
	if st.ProxyHealthy {
		pBadge := fmt.Sprintf(":%d", st.ProxyPort)
		addr := fmt.Sprintf("127.0.0.1:%d", st.ProxyPort)
		proxyPlain = fmt.Sprintf("    Proxy    %-6s  %s  ● Healthy", pBadge, addr)
		proxyStyled = fmt.Sprintf("    %sProxy%s    %s%-6s%s  %s%s%s  %s● Healthy%s",
			ansiDim, ansiReset,
			ansiGreen+ansiBold, pBadge, ansiReset,
			ansiWhite, addr, ansiReset,
			ansiGreen, ansiReset,
		)
	} else {
		proxyPlain = "    Proxy    --      ○ Stopped"
		proxyStyled = fmt.Sprintf("    %sProxy%s    %s--%s      %s○ Stopped%s",
			ansiDim, ansiReset,
			ansiDim, ansiReset,
			ansiRed, ansiReset,
		)
	}
	line(displayWidth(proxyPlain), proxyStyled)

	var sysPlain, sysStyled string
	if st.SysProxyOn {
		sysPlain = "    SysProxy         ● Enabled"
		sysStyled = fmt.Sprintf("    %sSysProxy%s         %s● Enabled%s", ansiDim, ansiReset, ansiGreen, ansiReset)
	} else {
		sysPlain = "    SysProxy         ○ Disabled"
		sysStyled = fmt.Sprintf("    %sSysProxy%s         %s○ Disabled%s", ansiDim, ansiReset, ansiDim, ansiReset)
	}
	line(displayWidth(sysPlain), sysStyled)

	// Tunnel & Account section
	b.WriteString(divBorder + "\n")
	sec2 := "  TUNNEL & ACCOUNT"
	line(displayWidth(sec2), "  "+ansiCyan+ansiBold+"TUNNEL & ACCOUNT"+ansiReset)

	vpnLabel, vpnColor := formatVPNLine(st)
	vpnLabel = truncatePlain(vpnLabel, w-21)
	vpnPlain := fmt.Sprintf("    VPN              %s", vpnLabel)
	vpnStyled := fmt.Sprintf("    %sVPN%s              %s%s%s", ansiDim, ansiReset, vpnColor, vpnLabel, ansiReset)
	line(displayWidth(vpnPlain), vpnStyled)

	acctLabel, acctColor := formatAccountLine(st)
	acctLabel = truncatePlain(acctLabel, w-21)
	acctPlain := fmt.Sprintf("    Account          %s", acctLabel)
	acctStyled := fmt.Sprintf("    %sAccount%s          %s%s%s", ansiDim, ansiReset, acctColor, acctLabel, ansiReset)
	line(displayWidth(acctPlain), acctStyled)

	// Quick actions
	b.WriteString(divBorder + "\n")
	sec3 := "  QUICK ACTIONS"
	line(displayWidth(sec3), "  "+ansiCyan+ansiBold+"QUICK ACTIONS"+ansiReset)

	act1Plain := "    [O / Enter] Open Browser       [C] Copy Web URL"
	act1Styled := fmt.Sprintf("    %s[O / Enter]%s Open Browser       %s[C]%s Copy Web URL",
		ansiCyan+ansiBold, ansiReset,
		ansiCyan+ansiBold, ansiReset,
	)
	line(displayWidth(act1Plain), act1Styled)

	act2Plain := "    [P] Copy Proxy Addr            [R] Refresh          [Q] Quit"
	act2Styled := fmt.Sprintf("    %s[P]%s Copy Proxy Addr            %s[R]%s Refresh          %s[Q]%s Quit",
		ansiCyan+ansiBold, ansiReset,
		ansiCyan+ansiBold, ansiReset,
		ansiRed+ansiBold, ansiReset,
	)
	line(displayWidth(act2Plain), act2Styled)

	// Notice / footer bar
	b.WriteString(divBorder + "\n")
	noticeText := truncatePlain(st.Notice, w-6)
	noticeIcon, noticeColor := "ℹ", ansiDim
	switch st.NoticeKind {
	case "ok":
		noticeIcon, noticeColor = "✓", ansiGreen
	case "warn":
		noticeIcon, noticeColor = "!", ansiAmber
	case "err":
		noticeIcon, noticeColor = "✕", ansiRed
	}
	noticePlain := fmt.Sprintf("  %s %s", noticeIcon, noticeText)
	noticeStyled := fmt.Sprintf("  %s%s %s%s", noticeColor, noticeIcon, noticeText, ansiReset)
	line(displayWidth(noticePlain), noticeStyled)

	b.WriteString(botBorder + "\n")
	return b.String()
}

func formatVPNLine(st dashboardState) (string, string) {
	status := strings.ToLower(strings.TrimSpace(st.VPNStatus))
	switch status {
	case "connected":
		detail := st.VPNServer
		if detail == "" {
			detail = "Active"
		}
		if st.VPNProtocol != "" {
			detail += " · " + st.VPNProtocol
		}
		return "● Connected (" + detail + ")", ansiGreen
	case "connecting":
		return "◐ Connecting", ansiAmber
	case "reconnecting":
		return "◐ Reconnecting", ansiAmber
	default:
		return "○ Disconnected", ansiDim
	}
}

func formatAccountLine(st dashboardState) (string, string) {
	if !st.SignedIn {
		return "○ Not signed in", ansiDim
	}
	label := st.AccountEmail
	if label == "" {
		label = st.AccountName
	}
	if label == "" {
		label = "Signed in"
	} else if st.AccountName != "" && st.AccountName != st.AccountEmail {
		label += " (" + st.AccountName + ")"
	}
	if st.AccountQuota != "" {
		label += " [" + st.AccountQuota + "]"
	}
	return "● " + label, ansiWhite
}

func extractPort(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Port()
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Seconds())
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func runeDisplayWidth(r rune) int {
	if r == 0 || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) || (r >= 0xFE00 && r <= 0xFE0F) {
		return 0
	}
	if r == '⚡' || r == '⏱' ||
		(r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0x9FFF) ||
		(r >= 0xAC00 && r <= 0xD7AF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE6F) ||
		(r >= 0xFF01 && r <= 0xFF60) ||
		(r >= 0x1F1E6 && r <= 0x1F1FF) ||
		(r >= 0x1F300 && r <= 0x1FAFF) {
		return 2
	}
	return 1
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeDisplayWidth(r)
	}
	return w
}

func truncatePlain(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if displayWidth(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if w+rw > maxWidth-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

func printPlainBanner(uiURL string, preferredPort int, paths *config.Paths) {
	port := launcher.FindHealthyPort(preferredPort, paths, true)
	fmt.Printf("AgyConnect %s\n", config.Version)
	fmt.Printf("  Web UI : %s\n", uiURL)
	if port > 0 {
		fmt.Printf("  Proxy  : 127.0.0.1:%d\n", port)
	}
	_ = api.OpenBrowser(uiURL)
}

func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip")
	case "linux":
		for _, tool := range [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		} {
			if path, err := exec.LookPath(tool[0]); err == nil {
				cmd = exec.Command(path, tool[1:]...)
				break
			}
		}
		if cmd == nil {
			return fmt.Errorf("no clipboard tool found")
		}
	default:
		return fmt.Errorf("unsupported OS")
	}

	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_, writeErr := io.WriteString(in, text)
	_ = in.Close()
	waitErr := cmd.Wait()
	if writeErr != nil {
		return writeErr
	}
	return waitErr
}
