package hostmodule

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// HTTP egress 安全默认值。
// 白名单为空 = 全部出站被拒（fail-closed）；管理员经
// SCRIPT_HTTP_ALLOWED_DOMAINS（逗号分隔，如 "hooks.slack.com,oapi.dingtalk.com"）放行域名。
const (
	defaultHTTPTimeout  = 10 * time.Second
	maxHTTPResponseBody = 1 << 20 // 1MB
	maxHTTPRequestBody  = 1 << 20 // 1MB
	defaultUserAgent    = "go-scripts-host/1.0"
	maxRedirects        = 3
)

// HTTPOptions 约束 http 模块的出站行为（跨语言共享，Lua/JS 同一套护栏）。
type HTTPOptions struct {
	// AllowedDomains 域名白名单（精确匹配子域需显式列出；空 = 全部拒绝）。
	AllowedDomains []string
	// Timeout 单请求超时（默认 10s，上限 30s）。
	Timeout time.Duration
	// MaxResponseBody 响应体上限字节（默认/上限 1MB）。
	MaxResponseBody int64
	// DenyLoopback 内网/环回地址硬禁开关（装配侧显式置 true 才生效）。
	// 开启后防 SSRF 是三层：URL 层拒私网/环回/链路本地 IP 字面量（点分与
	// IPv6 文本形态）、拨号前解析 hostname 并对**每一条** DNS 记录过同一张
	// 拦网表（白名单域名解析到内网 IP 的记录整名拒绝）、并且直接 dial 检验过
	// 的那个 IP——"校验的地址"与"连接的地址"是同一个，TOCTOU 重绑定窗口关闭。
	// **开启护栏时代理环境变量（HTTP_PROXY 等）不再生效**：走代理时拨号层
	// 拿到的是代理地址，护栏既无法审查代理之后的真实目标，又会把内网代理
	// （本机 clash / 公司 10.x 代理是常见形态）误当 SSRF 目标拒掉——沙箱的
	// 出口控制与黑盒代理跳转不相容，同 go-utils/notify 的 guarded client
	// 先例（护栏客户端不接代理）。置 false 为测试逃生门（httptest 监听
	// 127.0.0.1），整条 IP 防线关闭、白名单照常生效、代理语义保持原样。
	DenyLoopback bool
}

// EnvHTTPAllowedDomains http 出站白名单环境变量名（逗号分隔域名）。
const EnvHTTPAllowedDomains = "SCRIPT_HTTP_ALLOWED_DOMAINS"

// HTTPAllowlistFromEnv 从环境变量读取域名白名单构造 http 护栏。
// 未设置 = 空 = 全部出站拒绝（fail-closed）。
func HTTPAllowlistFromEnv() HTTPOptions {
	raw := strings.TrimSpace(os.Getenv(EnvHTTPAllowedDomains))
	opts := HTTPOptions{DenyLoopback: true}
	if raw == "" {
		return opts
	}
	for _, d := range strings.Split(raw, ",") {
		if d = strings.TrimSpace(d); d != "" {
			opts.AllowedDomains = append(opts.AllowedDomains, d)
		}
	}
	return opts
}

// NormalizeHTTPOptions 填充默认值并收敛越界配置。
func NormalizeHTTPOptions(o HTTPOptions) HTTPOptions {
	if o.Timeout <= 0 || o.Timeout > 30*time.Second {
		o.Timeout = defaultHTTPTimeout
	}
	if o.MaxResponseBody <= 0 || o.MaxResponseBody > maxHTTPResponseBody {
		o.MaxResponseBody = maxHTTPResponseBody
	}
	// trim 空项并小写化
	domains := make([]string, 0, len(o.AllowedDomains))
	for _, d := range o.AllowedDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" {
			domains = append(domains, d)
		}
	}
	o.AllowedDomains = domains
	return o
}

// blockedNets SSRF 拦网的地址段。
//
// 为什么是一张显式 CIDR 表而不是 net.IP 的一组布尔判断：布尔法会漏掉
// 100.64.0.0/10（CGNAT，Go 的 IsPrivate 只认 RFC1918 三段，且其文档明写
// "不得用于访问控制"），而这张表里每一项都是"本进程真能打到东西"的段：
// 环回、RFC1918、CGNAT、链路本地（含 169.254.169.254 这块云元数据端点）、
// 组播与保留段。表还有一个好处：想知道防线是什么，读这一处就够。
var blockedNets = mustParseNets(
	"0.0.0.0/8", // "本网络"：部分实现把 0.x 当本地
	"10.0.0.0/8",
	"100.64.0.0/10", // CGNAT：K8s 服务网段常落在这里
	"127.0.0.0/8",
	"169.254.0.0/16", // 链路本地 + 云厂商元数据端点
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15", // 基准测试段
	"224.0.0.0/4",
	"240.0.0.0/4",
	"::/128",      // IPv6 unspecified
	"::1/128",
	"64:ff9b::/96", // NAT64 well-known prefix
	"fc00::/7",     // IPv6 ULA
	"fe80::/10",
	"ff00::/8", // IPv6 multicast
)

// mustParseNets 解析拦网表；写错在包初始化期 panic，不留到第一次出站才报错。
func mustParseNets(cidrs ...string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, parsed, err := net.ParseCIDR(c)
		if err != nil {
			panic(fmt.Sprintf("hostmodule: bad blocked CIDR %q: %v", c, err))
		}
		nets = append(nets, parsed)
	}
	return nets
}

// IsBlockedIP 报告地址是否落在 SSRF 拦网表里。
// 返回的 reason 会进错误文案，所以要能看懂"为什么这条被拦"。
func IsBlockedIP(ip net.IP) (bool, string) {
	if ip == nil {
		return true, "not an IP address"
	}
	for _, parsed := range blockedNets {
		if parsed.Contains(ip) {
			return true, "inside the blocked range " + parsed.String()
		}
	}
	return false, ""
}

// CheckAllowedURL 校验 URL：仅 http(s)、host 必须精确命中白名单
// （支持 "*.example.com" 通配一级子域；裸 "example.com" 不含子域）。
// DenyLoopback 开启时，host 是 IP 字面量的（点分十进制与 IPv6 文本形态，
// 经 ParseIP 归一化判定）还要过 SSRF 拦网表——此前只比对 5 个字符串字面量，
// 全部私网段都能溜过去；非 IP 形态的变形串（十进制整数等）ParseIP 不认，
// 它们同样过不了拨号期的 DNS 解析，不会成为可达地址。
func CheckAllowedURL(rawURL string, allowed []string, denyLoopback bool) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only http/https schemes are allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return errors.New("url host is empty")
	}
	// 环回/元数据地址硬禁（防 SSRF 基线）；DenyLoopback=false 仅为测试逃生门
	if denyLoopback {
		if host == "localhost" {
			return fmt.Errorf("host %q is not allowed", host)
		}
		if ip := net.ParseIP(host); ip != nil {
			if blocked, reason := IsBlockedIP(ip); blocked {
				return fmt.Errorf("host %q is not allowed: %s", host, reason)
			}
		}
	}

	for _, pattern := range allowed {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == host {
			return nil
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := strings.TrimPrefix(pattern, "*")
			// 仅匹配一级子域：a.example.com 命中 *.example.com；a.b.example.com 与 .example.com 不命中
			if strings.HasSuffix(host, suffix) {
				prefix := strings.TrimSuffix(host, suffix)
				if prefix != "" && !strings.Contains(prefix, ".") {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("host %q is not in the allowed domains list", host)
}

// HTTPRequest 执行受限的出站请求（核心实现，Lua/JS 适配层共用）。
// options: method(GET默认)、headers(map)、body(string)。
// 返回: {status, body, headers(map, 全小写键)}。
func HTTPRequest(ctx context.Context, client *http.Client, rawURL, method string, headers map[string]string, body string, maxBody int64) (map[string]any, error) {
	var bodyReader io.Reader
	if body != "" {
		if int64(len(body)) > maxHTTPRequestBody {
			return nil, errors.New("request body exceeds 1MB limit")
		}
		bodyReader = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	for k, v := range headers {
		// 不允许脚本伪装/覆盖防护头
		lk := strings.ToLower(k)
		if lk == "host" || lk == "user-agent" || lk == "content-length" {
			continue
		}
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(respBody)) > maxBody {
		return nil, errors.New("response body exceeds size limit")
	}

	respHeaders := make(map[string]string, len(resp.Header))
	for k, vs := range resp.Header {
		if len(vs) > 0 {
			respHeaders[strings.ToLower(k)] = vs[0]
		}
	}

	return map[string]any{
		"status":  resp.StatusCode,
		"body":    string(respBody),
		"headers": respHeaders,
	}, nil
}

// BuildHTTPClient 构造带重定向限制的出站客户端。
// 重定向每次跳转都会重新校验白名单（CheckRedirect 内），防止白名单域名 302 到内网。
// DenyLoopback 开启时拨号层也设防：解析 hostname、对每条 DNS 记录过拦网表、
// 直接 dial 检验过的那个 IP——URL 校验与真实连接之间不再有第二次解析，
// DNS 重绑定（校验时公网、连接时内网）的 TOCTOU 窗口就此关闭。
// 护栏开启时代理环境变量不生效（Proxy 置 nil）：走代理时 DialContext 拿到的
// 是代理地址，拦网表会把内网代理误拒、也审查不到代理之后的真实目标。
func BuildHTTPClient(opts HTTPOptions) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}

	var transport *http.Transport
	if opts.DenyLoopback {
		// 裸 Transport：无代理（理由见 DenyLoopback 注释），拨号换设防版本，
		// 并设置与 DefaultTransport 一致的空闲连接与 TLS 握手超时以防连接泄漏。
		transport = &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialGuarded(ctx, dialer, network, addr)
			},
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
	} else {
		// 逃生门保持既有行为：DefaultTransport 克隆（代理环境变量 + HTTP/2）。
		transport = http.DefaultTransport.(*http.Transport).Clone()
	}

	return &http.Client{
		Timeout:   opts.Timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			return CheckAllowedURL(req.URL.String(), opts.AllowedDomains, opts.DenyLoopback)
		},
	}
}

// dialGuarded 解析 addr 的 hostname，挑一个不在拦网表里的 IP 直连。
//
// 一个名字只要有一条记录指向内网就整条拒掉：允许"混着指"等于把
// "这一次到底打到了哪"交给 DNS 的返回顺序。
func dialGuarded(ctx context.Context, dialer *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("bad dial address %q: %w", addr, err)
	}

	// "ip" 而非 network：这里要的是"两种族都查"，而 network 传的是 tcp/tcp4/tcp6 这类协议名。
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %q failed: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("%q resolves to no address", host)
	}

	// 先校验全部解析记录：只要有一条指向拦网段就整条拒掉，避免先连上公网 IP
	// 而在遍历结束前就返回，违背“任一记录命中内网即整条拒绝”的约束。
	for _, ip := range ips {
		if blocked, reason := IsBlockedIP(ip.IP); blocked {
			return nil, fmt.Errorf("host %q resolves to %s which is %s — off-host requests must point at a public address",
				host, ip.IP.String(), reason)
		}
	}

	for _, ip := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr != nil {
			// 这个 IP 试不通就接着试下一个：多 A 记录（v4/v6 双栈）是常态，
			// 拿第一条的连接失败当整次请求的失败会误判。
			err = dialErr
			continue
		}
		return conn, nil
	}

	return nil, fmt.Errorf("dial %q failed: %w", addr, err)
}

// errInvalid 构造脚本侧参数错误（goja 桥接后转 JS 异常）。
func errInvalid(msg string) error { return errors.New(msg) }

// ModuleHTTP 构建语言无关的 http 模块（JS 等基于 map[string]any 桥接的语言使用）。
// 与 Lua 版（go-scripts/lua/host）共用本包 NormalizeHTTPOptions/BuildHTTPClient/CheckAllowedURL/HTTPRequest 护栏：
// 白名单 fail-closed、重定向逐跳复检、超时/体积上限。
// 返回的函数 (T, error) 形态在 goja 桥接下转为 JS 异常。
func ModuleHTTP(opts HTTPOptions) ModuleDef {
	normalized := NormalizeHTTPOptions(opts)
	client := BuildHTTPClient(normalized)

	blocked := func(rawURL string) error {
		if err := CheckAllowedURL(rawURL, normalized.AllowedDomains, normalized.DenyLoopback); err != nil {
			return errInvalid("http blocked: " + err.Error())
		}
		return nil
	}

	return ModuleDef{
		Name: "http",
		Funcs: map[string]any{
			// request(url, options?) → {status, body, headers}
			"request": func(rawURL string, options ...map[string]any) (map[string]any, error) {
				if err := blocked(rawURL); err != nil {
					return nil, err
				}
				method := "GET"
				headers := map[string]string{}
				body := ""
				if len(options) > 0 && options[0] != nil {
					o := options[0]
					if m, ok := o["method"].(string); ok && m != "" {
						method = strings.ToUpper(m)
					}
					if h, ok := o["headers"].(map[string]any); ok {
						for k, v := range h {
							headers[k] = toStringValue(v)
						}
					}
					if b, ok := o["body"].(string); ok {
						body = b
					}
				}
				return HTTPRequest(context.Background(), client, rawURL, method, headers, body, normalized.MaxResponseBody)
			},
			// get(url) → {status, body, headers}
			"get": func(rawURL string) (map[string]any, error) {
				if err := blocked(rawURL); err != nil {
					return nil, err
				}
				return HTTPRequest(context.Background(), client, rawURL, http.MethodGet, nil, "", normalized.MaxResponseBody)
			},
			// post(url, body, contentType?) → {status, body, headers}
			"post": func(rawURL, body string, contentType ...string) (map[string]any, error) {
				if err := blocked(rawURL); err != nil {
					return nil, err
				}
				ct := "application/json"
				if len(contentType) > 0 && contentType[0] != "" {
					ct = contentType[0]
				}
				return HTTPRequest(context.Background(), client, rawURL, http.MethodPost,
					map[string]string{"Content-Type": ct}, body, normalized.MaxResponseBody)
			},
		},
	}
}

func toStringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}
