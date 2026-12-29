// Orange 特有：按账号和出站接口显式应用压缩策略，未设置时交给原有域名规则。
package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrOrangeCompressionConflict = errors.New("compression settings changed")
	ErrOrangeCompressionInput    = errors.New("invalid compression options")
	ErrOrangeCompressionBusy     = errors.New("compression probe already running")
)

type OrangeCodecState struct {
	Result      string `json:"result,omitempty"`
	TestedAt    int64  `json:"tested_at,omitempty"`
	Enabled     bool   `json:"enabled"`
	Stream      bool   `json:"stream,omitempty"`
	PausedUntil int64  `json:"paused_until,omitempty"`
	Rejected    bool   `json:"rejected,omitempty"`
}

type OrangeCodecResults struct {
	Zstd OrangeCodecState `json:"zstd"`
	Gzip OrangeCodecState `json:"gzip"`
}

func (r *OrangeCodecResults) Codec(name string) *OrangeCodecState {
	if name == "zstd" {
		return &r.Zstd
	}
	return &r.Gzip
}

type OrangeCompressionPolicy struct {
	AccountID          int64              `json:"-"`
	Endpoint           string             `json:"endpoint"`
	Target             string             `json:"-"`
	CredentialRevision string             `json:"-"`
	Version            int64              `json:"version"`
	Mode               string             `json:"mode"`
	ActiveCoding       string             `json:"active_coding,omitempty"` // 仅返回给面板，不持久化。
	Results            OrangeCodecResults `json:"results"`
	Stale              bool               `json:"stale,omitempty"`
}

func (p OrangeCompressionPolicy) Coding(now time.Time) string {
	for _, name := range []string{"zstd", "gzip"} {
		c := p.Results.Codec(name)
		if (p.Mode == "auto" || p.Mode == name) && c.Enabled && !c.Rejected && c.PausedUntil <= now.Unix() {
			return name
		}
	}
	return "identity"
}

func (p *OrangeCompressionPolicy) apply(mode string, now time.Time) error {
	switch mode {
	case "stream":
		return p.enableStreaming(now)
	case "buffered":
		return p.disableStreaming()
	case "off", "inherit", "auto", "zstd", "gzip":
	default:
		return ErrOrangeCompressionInput
	}
	copy := *p
	copy.Mode = mode
	// 自动选择优先沿用已测通的算法。没有通过记录时也允许管理员直接启用。
	hasPassed := copy.Results.Zstd.Result == "passed" || copy.Results.Gzip.Result == "passed"
	for _, name := range []string{"zstd", "gzip"} {
		c := copy.Results.Codec(name)
		passed := c.Result == "passed"
		allowed := passed || (!c.Rejected && (c.Result == "" || c.Result == "unknown"))
		c.Enabled = allowed && (mode == name || (mode == "auto" && (!hasPassed || passed)))
		if c.Enabled {
			c.Rejected = false
			// 保存策略不能提前解除上游 415 暂停，也不伪造测试结果。
			if c.PausedUntil <= now.Unix() {
				c.PausedUntil = 0
			}
		} else {
			c.Stream = false
		}
	}
	if mode != "off" && mode != "inherit" && !copy.Results.Zstd.Enabled && !copy.Results.Gzip.Enabled {
		return ErrOrangeCompressionInput
	}
	*p = copy
	return nil
}

// OrangeCompressionTarget 不保存地址、查询参数、代理凭据或密钥。变更凭据时单独校验服务端版本。
func OrangeCompressionTarget(u *url.URL) string {
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	origin := strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(origin+u.EscapedPath())))
}

func OrangeCredentialRevision(secret, token, proxy string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "orange-compression-v1\x00%s\x00%s", token, proxy)
	return hex.EncodeToString(mac.Sum(nil))
}

type OrangeTrafficRow struct {
	Encoding string `json:"encoding"`
	Count    int64  `json:"count"`
	Raw      int64  `json:"raw"`
	Sent     int64  `json:"sent"`
}

type OrangeCompressionStore interface {
	LoadPolicy(context.Context, int64, string) (OrangeCompressionPolicy, error)
	SavePolicy(context.Context, OrangeCompressionPolicy) error
	ClaimProbe(context.Context, int64) (func(), error)
	CompressionStats(context.Context, int64, int) ([]OrangeTrafficRow, error)
}

type OrangeCompressionProbe struct {
	Encoding string `json:"encoding"`
	Stream   bool   `json:"stream,omitempty"`
	Result   string `json:"result"`
	Status   int    `json:"status,omitempty"`
	Raw      int64  `json:"raw"`
	Sent     int64  `json:"sent"`
}
type orangeProbeKey struct{}

func OrangeProbeFromRequest(req *http.Request) *OrangeCompressionProbe {
	p, _ := req.Context().Value(orangeProbeKey{}).(*OrangeCompressionProbe)
	return p
}

type OrangeCompressionReport struct {
	Policy   OrangeCompressionPolicy  `json:"policy"`
	Attempts []OrangeCompressionProbe `json:"attempts,omitempty"`
}
type OrangeCompressionInput struct {
	Endpoint string
	Model    string
	Version  int64
	Mode     string
}

func (s *AccountTestService) orangeStore() (OrangeCompressionStore, error) {
	provider, ok := s.httpUpstream.(interface{ OrangeCompressionStore() OrangeCompressionStore })
	if !ok || provider.OrangeCompressionStore() == nil {
		return nil, errors.New("compression store unavailable")
	}
	return provider.OrangeCompressionStore(), nil
}

func (s *AccountTestService) OrangeCompressionStats(ctx context.Context, id int64, hours int) ([]OrangeTrafficRow, error) {
	if hours != 24 && hours != 168 {
		return nil, ErrOrangeCompressionInput
	}
	store, err := s.orangeStore()
	if err != nil {
		return nil, err
	}
	return store.CompressionStats(ctx, id, hours)
}

type orangeProbeTarget struct {
	account  *Account
	address  string
	proxy    string
	token    string
	target   string
	revision string
}

func (s *AccountTestService) orangeTarget(ctx context.Context, id int64, endpoint string) (orangeProbeTarget, error) {
	var t orangeProbeTarget
	a, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return t, err
	}
	if a == nil || a.Type != AccountTypeAPIKey {
		return t, ErrOrangeCompressionInput
	}
	t.account = a
	var base string
	switch {
	case a.Platform == PlatformOpenAI && (endpoint == "chat" || endpoint == "responses"):
		base = a.GetOpenAIBaseURL()
		t.token = a.GetOpenAIProtocolAPIKey()
	case a.Platform == PlatformAnthropic && endpoint == "messages":
		base = a.GetBaseURL()
		t.token = a.GetCredential("api_key")
	default:
		return t, ErrOrangeCompressionInput
	}
	if a.ProxyID != nil {
		if a.Proxy == nil {
			return t, ErrOrangeCompressionInput
		}
		t.proxy = a.Proxy.URL()
	}
	if t.token == "" {
		return t, ErrOrangeCompressionInput
	}
	base, err = s.validateUpstreamBaseURL(base)
	if err != nil {
		return t, ErrOrangeCompressionInput
	}
	switch endpoint {
	case "chat":
		t.address = buildOpenAIChatCompletionsURL(base)
	case "responses":
		t.address = buildOpenAIResponsesURLForPlatform(a.Platform, base)
	case "messages":
		t.address = buildAnthropicMessagesURL(base)
	}
	u, err := url.Parse(t.address)
	if err != nil || u.User != nil || u.Host == "" {
		return t, ErrOrangeCompressionInput
	}
	t.target = OrangeCompressionTarget(u)
	t.revision = OrangeCredentialRevision(s.cfg.JWT.Secret, t.token, t.proxy)
	return t, nil
}

func (s *AccountTestService) OrangeCompression(ctx context.Context, id int64, action string, in OrangeCompressionInput) (OrangeCompressionReport, error) {
	var report OrangeCompressionReport
	store, err := s.orangeStore()
	if err != nil {
		return report, err
	}
	t, err := s.orangeTarget(ctx, id, in.Endpoint)
	if err != nil {
		return report, err
	}
	p, err := store.LoadPolicy(ctx, id, in.Endpoint)
	if err != nil {
		return report, err
	}
	if p.Target != t.target || p.CredentialRevision != t.revision {
		fallback := "inherit"
		if p.Version > 0 && p.Mode != "inherit" {
			fallback = "off"
		}
		p = OrangeCompressionPolicy{AccountID: id, Endpoint: in.Endpoint, Version: p.Version, Target: t.target, CredentialRevision: t.revision, Mode: fallback, Stale: p.Version > 0}
	}
	if action == "read" {
		report.Policy = p.forReport()
		return report, nil
	}
	if in.Version != p.Version {
		return report, ErrOrangeCompressionConflict
	}
	switch action {
	case "apply":
		if err = p.apply(in.Mode, time.Now()); err != nil {
			return report, err
		}
	case "test":
		if (in.Mode != "auto" && in.Mode != "gzip" && in.Mode != "zstd" && in.Mode != "stream") || strings.TrimSpace(in.Model) == "" || len(in.Model) > 256 || !t.account.IsModelSupported(in.Model) {
			return report, ErrOrangeCompressionInput
		}
		release, err := store.ClaimProbe(ctx, id)
		if err != nil {
			return report, err
		}
		defer release()
		if in.Mode == "stream" {
			report.Attempts, err = s.orangeVerifyStream(ctx, t, in, &p)
			if err != nil {
				return report, err
			}
			break
		}
		report.Attempts, err = s.orangeRunProbes(ctx, t, in)
		if err != nil {
			return report, err
		}
		if len(report.Attempts) < 2 {
			report.Policy = p.forReport()
			return report, nil
		}
		for _, step := range report.Attempts {
			if step.Encoding == "identity" {
				continue
			}
			c := p.Results.Codec(step.Encoding)
			c.Result = step.Result
			c.TestedAt = time.Now().Unix()
			// 探针不能替管理员开启生产压缩，重新应用时才采纳本次结论。
		}
	default:
		return report, ErrOrangeCompressionInput
	}
	latest, err := s.orangeTarget(ctx, id, in.Endpoint)
	if err != nil {
		return report, err
	}
	if latest.target != t.target || latest.revision != t.revision {
		return report, ErrOrangeCompressionConflict
	}
	p.Stale = false
	if err = store.SavePolicy(ctx, p); err != nil {
		return report, err
	}
	p.Version++
	report.Policy = p.forReport()
	return report, nil
}
