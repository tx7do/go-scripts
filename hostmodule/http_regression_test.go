package hostmodule

import (
	"context"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsBlockedIP_IPv6AndNAT64(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"::", true},
		{"::1", true},
		{"ff02::1", true},
		{"64:ff9b::127.0.0.1", true},
		{"fc00::1", true},
		{"fe80::1", true},
		{"93.184.216.34", false},
		{"2606:2800:220:1:248:1893:25c8:1946", false},
	}
	for _, tc := range cases {
		blocked, reason := IsBlockedIP(net.ParseIP(tc.ip))
		assert.Equal(t, tc.blocked, blocked, "ip=%s reason=%s", tc.ip, reason)
	}
}

func TestCheckAllowedURL_WildcardEdgeCases(t *testing.T) {
	allowed := []string{" *.Example.COM "}

	assert.NoError(t, CheckAllowedURL("https://api.example.com/v1", allowed, true))
	assert.Error(t, CheckAllowedURL("https://.example.com/v1", allowed, true))
	assert.Error(t, CheckAllowedURL("https://a.b.example.com/v1", allowed, true))
	assert.Error(t, CheckAllowedURL("https://example.com/v1", allowed, true))
	assert.Error(t, CheckAllowedURL("ftp://api.example.com/v1", allowed, true))
	assert.Error(t, CheckAllowedURL("https:///nohost", allowed, true))
}

func TestHTTPRequest_LimitsAndHeaderStripping(t *testing.T) {
	var gotUA, gotHost, gotCustom string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotHost = r.Host
		gotCustom = r.Header.Get("X-Custom")
		w.Header().Set("X-Resp", "ok")
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	client := BuildHTTPClient(HTTPOptions{
		AllowedDomains: []string{"127.0.0.1"},
		DenyLoopback:   false,
		Timeout:        2 * time.Second,
	})

	resp, err := HTTPRequest(context.Background(), client, srv.URL, http.MethodGet, map[string]string{
		"User-Agent":     "evil",
		"Host":           "evil.com",
		"Content-Length": "999",
		"X-Custom":       "val",
	}, "", 1024)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp["status"])
	assert.Equal(t, "hello", resp["body"])
	assert.Equal(t, defaultUserAgent, gotUA)
	assert.NotEqual(t, "evil.com", gotHost)
	assert.Equal(t, "val", gotCustom)

	// Request body limit > 1MB
	_, err = HTTPRequest(context.Background(), client, srv.URL, http.MethodPost, nil, strings.Repeat("a", maxHTTPRequestBody+1), 1024)
	assert.Error(t, err)

	// Response body limit
	_, err = HTTPRequest(context.Background(), client, srv.URL, http.MethodGet, nil, "", 3)
	assert.Error(t, err)
}

func TestDialGuarded_BlocksLoopbackAndBadAddr(t *testing.T) {
	d := &net.Dialer{Timeout: time.Second}
	_, err := dialGuarded(context.Background(), d, "tcp", "not-a-host-port")
	assert.Error(t, err)

	_, err = dialGuarded(context.Background(), d, "tcp", "127.0.0.1:80")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "blocked range")
}

func TestModuleHTTP_AndAllowlistFromEnv(t *testing.T) {
	t.Setenv(EnvHTTPAllowedDomains, "Example.com, *.api.test ")
	opts := HTTPAllowlistFromEnv()
	assert.Equal(t, []string{"Example.com", "*.api.test"}, opts.AllowedDomains)
	assert.True(t, opts.DenyLoopback, "HTTPAllowlistFromEnv must fail-closed with DenyLoopback=true")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.Method))
	}))
	defer srv.Close()

	mod := ModuleHTTP(HTTPOptions{
		AllowedDomains: []string{"127.0.0.1"},
		DenyLoopback:   false,
	})
	getFn := mod.Funcs["get"].(func(string) (map[string]any, error))
	postFn := mod.Funcs["post"].(func(string, string, ...string) (map[string]any, error))
	reqFn := mod.Funcs["request"].(func(string, ...map[string]any) (map[string]any, error))

	res, err := getFn(srv.URL)
	require.NoError(t, err)
	assert.Equal(t, "GET", res["body"])

	res, err = postFn(srv.URL, "payload")
	require.NoError(t, err)
	assert.Equal(t, "POST", res["body"])

	res, err = reqFn(srv.URL, map[string]any{"method": "PUT", "body": "x", "headers": map[string]any{"X-A": "1"}})
	require.NoError(t, err)
	assert.Equal(t, "PUT", res["body"])

	_, err = getFn("http://blocked.example.com")
	assert.Error(t, err)
}

func TestModuleUtil_SleepEdgeCasesAndFormatOverflow(t *testing.T) {
	mod := ModuleUtil(10 * time.Millisecond)
	sleepFn := mod.Funcs["sleep"].(func(float64))

	// NaN and negative should return immediately without panic or long sleep.
	start := time.Now()
	sleepFn(math.NaN())
	sleepFn(-1)
	assert.Less(t, time.Since(start), 50*time.Millisecond)

	// +Inf should be clamped to cap (10ms), not overflow to negative/infinite.
	start = time.Now()
	sleepFn(math.Inf(1))
	elapsed := time.Since(start)
	assert.GreaterOrEqual(t, elapsed, 5*time.Millisecond)
	assert.Less(t, elapsed, 200*time.Millisecond)

	// Large float64 must not overflow int in convertForFormatVal.
	large := 1e20
	got := convertForFormatVal(large)
	assert.Equal(t, large, got)
	assert.Equal(t, 42, convertForFormatVal(42.0))
	assert.Equal(t, 42.5, convertForFormatVal(42.5))
}
