package hostmodule

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.8.8.8", // 环回
		"0.0.0.0",         // "本网络"
		"10.1.2.3",        // RFC1918
		"172.16.0.9",      // RFC1918
		"172.31.255.255",  // RFC1918 上沿
		"192.168.1.1",     // RFC1918
		"100.64.1.1",      // CGNAT（IsPrivate 漏、表里有）
		"169.254.169.254", // 云元数据端点
		"198.18.0.5",      // 基准测试段
		"224.0.0.1",       // 组播
		"240.0.0.1",       // 保留
		"::1",             // v6 环回
		"fc00::1",         // v6 ULA
		"fe80::1",         // v6 链路本地
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("bad test ip %q", s)
		}
		if ok, _ := IsBlockedIP(ip); !ok {
			t.Errorf("IsBlockedIP(%s) = false, want true", s)
		}
	}

	allowed := []string{
		"8.8.8.8", "1.1.1.1",
		"172.32.0.1",           // 172.16/12 上沿之外
		"198.20.0.1",           // 198.18/15 之外
		"2606:4700:4700::1111", // 公网 v6
	}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("bad test ip %q", s)
		}
		if ok, _ := IsBlockedIP(ip); ok {
			t.Errorf("IsBlockedIP(%s) = true, want false", s)
		}
	}

	if ok, _ := IsBlockedIP(nil); !ok {
		t.Error("IsBlockedIP(nil) = false, want true")
	}
}

// URL 层的 IP 字面量防线：白名单显式放行这些主机名（否则先死在白名单），
// DenyLoopback 开启时仍要被拦网表拒掉——此前只比对 5 个字符串字面量。
func TestCheckAllowedURLIPLiterals(t *testing.T) {
	cases := []struct {
		url       string
		whitelist string
		wantErr   bool
	}{
		{"http://10.0.0.5/x", "10.0.0.5", true},
		{"http://169.254.169.254/latest/meta-data/", "169.254.169.254", true},
		{"http://[::1]/", "::1", true},
		{"http://192.168.1.1/", "192.168.1.1", true},
		{"http://8.8.8.8/", "8.8.8.8", false},
		{"http://localhost/", "localhost", true},
	}
	for _, tc := range cases {
		err := CheckAllowedURL(tc.url, []string{tc.whitelist}, true)
		if tc.wantErr && err == nil {
			t.Errorf("CheckAllowedURL(%s) with loopback deny = nil, want error", tc.url)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("CheckAllowedURL(%s) = %v, want nil", tc.url, err)
		}
	}

	// 逃生门：DenyLoopback=false 时 IP 防线整条关闭（httptest 场景），白名单照常生效。
	if err := CheckAllowedURL("http://127.0.0.1/", []string{"127.0.0.1"}, false); err != nil {
		t.Errorf("escape hatch should pass whitelisted loopback, got %v", err)
	}
}

// 拨号层防线 e2e：localhost 在真实解析后（127.0.0.1 / ::1）被拦网表拒掉，
// 一条连接都没建立。URL 层拦的是"localhost"字面量，这一层拦的是解析结果——
// 白名单域名指到内网 IP 的记录走的就是这条路。
func TestDialGuardedBlocksPrivateResolution(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// 借 httptest 的端口，主机名换成 localhost：解析必回环回/::1。
	addr := strings.Replace(srv.Listener.Addr().String(), "127.0.0.1", "localhost", 1)

	dialer := &net.Dialer{Timeout: 2 * time.Second}
	_, err := dialGuarded(context.Background(), dialer, "tcp", addr)
	if err == nil {
		t.Fatal("dialGuarded(localhost) should be blocked, got nil")
	}
	if !strings.Contains(err.Error(), "inside the blocked range") {
		t.Errorf("error should carry the blocked-range reason, got %v", err)
	}
}

func TestModuleHTTPEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host := srv.Listener.Addr().(*net.TCPAddr).IP.String()

	// 逃生门 + 白名单命中：请求放行。
	mod := ModuleHTTP(HTTPOptions{
		AllowedDomains: []string{host},
		DenyLoopback:   false,
		Timeout:        2 * time.Second,
	})
	get, _ := mod.Funcs["get"].(func(string) (map[string]any, error))
	resp, err := get(srv.URL)
	if err != nil {
		t.Fatalf("get via escape hatch failed: %v", err)
	}
	if resp["status"] != http.StatusOK {
		t.Errorf("status = %v, want 200", resp["status"])
	}

	// DenyLoopback 开启：127.0.0.1 在 URL 层就被拒，且错误带白名单外提示。
	mod = ModuleHTTP(HTTPOptions{
		AllowedDomains: []string{host},
		DenyLoopback:   true,
		Timeout:        2 * time.Second,
	})
	get, _ = mod.Funcs["get"].(func(string) (map[string]any, error))
	if _, err = get(srv.URL); err == nil {
		t.Error("get with loopback deny should fail, got nil")
	}
}

// 护栏开启时代理环境变量不生效（Proxy nil）：走代理时 DialContext 拿到的是
// 代理地址，拦网表会把内网代理误拒、也审查不到代理之后的真实目标。
// 逃生门模式保持既有行为（DefaultTransport 的代理语义）。
func TestBuildHTTPClientProxySemantics(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")

	guarded := BuildHTTPClient(NormalizeHTTPOptions(HTTPOptions{DenyLoopback: true}))
	if tr, ok := guarded.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Error("guarded client must not honor proxy env (Proxy should be nil)")
	}

	escape := BuildHTTPClient(NormalizeHTTPOptions(HTTPOptions{DenyLoopback: false}))
	tr, ok := escape.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Error("escape-hatch client should keep the default proxy semantics")
	}
}
