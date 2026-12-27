package client

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

func GetProxyURL() string {
	proxyAddr := os.Getenv("HTTP_PROXY")
	if proxyAddr == "" {
		proxyAddr = os.Getenv("http_proxy")
	}
	if proxyAddr == "" {
		proxyAddr = os.Getenv("HTTPS_PROXY")
		if proxyAddr == "" {
			proxyAddr = os.Getenv("https_proxy")
		}
	}
	if proxyAddr == "" {
		proxyAddr = os.Getenv("ALL_PROXY")
		if proxyAddr == "" {
			proxyAddr = os.Getenv("all_proxy")
		}
	}

	return proxyAddr
}

func NewClient(timeoutSeconds ...int) (tls_client.HttpClient, error) {
	timeout := 600
	if len(timeoutSeconds) > 0 && timeoutSeconds[0] > 0 {
		timeout = timeoutSeconds[0]
	}
	return NewClientWithOptions(timeout)
}

// ProviderClient returns a lazy client getter for a stateless API. Each
// provider owns one pool with fixed TLS options. Never persist response
// cookies across turns, and retire idle connections if the config changes.
func ProviderClient(options ...tls_client.HttpClientOption) func() (tls_client.HttpClient, error) {
	var mu sync.Mutex
	var cached tls_client.HttpClient
	var proxy, profile string
	options = append(options, tls_client.WithCookieJar(nil))
	return func() (tls_client.HttpClient, error) {
		mu.Lock()
		defer mu.Unlock()
		p, t := GetProxyURL(), os.Getenv("TLS_CLIENT_PROFILE")
		if cached != nil && proxy == p && profile == t {
			return cached, nil
		}
		c, err := NewClientWithOptions(0, options...)
		if err != nil {
			return nil, err
		}
		if cached != nil {
			cached.CloseIdleConnections()
		}
		cached, proxy, profile = c, p, t
		return c, nil
	}
}

// NewClientWithOptions builds a tls-client with shared timeout, dialer, and proxy config plus caller overrides.
func NewClientWithOptions(timeoutSeconds int, extra ...tls_client.HttpClientOption) (tls_client.HttpClient, error) {
	return newClient(timeoutSeconds, false, extra...)
}

// NewPageClient is NewClientWithOptions for fetching pages: it follows redirects instead of
// handing the caller a 301 with an empty body.
func NewPageClient(timeoutSeconds int, extra ...tls_client.HttpClientOption) (tls_client.HttpClient, error) {
	return newClient(timeoutSeconds, true, extra...)
}

var (
	pageClientOnce sync.Once
	pageClient     tls_client.HttpClient
	pageClientErr  error
)

// DefaultPageClient is a shared page client, so cookies set by one fetch (cf_clearance, session
// ids) are sent by the next. shortcut: proxy/TLS env changes need a restart, upgrade when a
// caller has to reconfigure the client mid-run.
func DefaultPageClient() (tls_client.HttpClient, error) {
	pageClientOnce.Do(func() {
		pageClient, pageClientErr = NewPageClient(15)
	})
	return pageClient, pageClientErr
}

func newClient(timeoutSeconds int, followRedirects bool, extra ...tls_client.HttpClientOption) (tls_client.HttpClient, error) {
	timeout := 600
	if timeoutSeconds > 0 {
		timeout = timeoutSeconds
	}

	options := []tls_client.HttpClientOption{
		tls_client.WithTimeoutSeconds(timeout),
		tls_client.WithDialer(net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}),
		// Allow overriding TLS fingerprint via env; default stays Firefox_148.
		tls_client.WithClientProfile(func() profiles.ClientProfile {
			p := profiles.Firefox_148
			switch strings.ToLower(os.Getenv("TLS_CLIENT_PROFILE")) {
			case "firefox_133", "ff133":
				p = profiles.Firefox_133
			case "firefox_117", "ff117", "":
				// keep default
			}
			return p
		}()),
		tls_client.WithCookieJar(tls_client.NewCookieJar()),
		// tls_client.WithInsecureSkipVerify(),
	}

	if !followRedirects {
		options = append(options, tls_client.WithNotFollowRedirects())
	}

	proxyAddr := GetProxyURL()
	if proxyAddr != "" {
		if strings.HasPrefix(proxyAddr, "http://") || strings.HasPrefix(proxyAddr, "socks5://") || strings.HasPrefix(proxyAddr, "socks5h://") {
			options = append(options, tls_client.WithProxyUrl(proxyAddr))
		} else {
			if !strings.HasPrefix(proxyAddr, "#") {
				fmt.Fprintf(os.Stderr, "Warning: Invalid proxy format %q, must start with http://, socks5://, or socks5h://\n", proxyAddr)
			}
		}
	}

	options = append(options, extra...)
	return tls_client.NewHttpClient(tls_client.NewNoopLogger(), options...)
}

func NewStandardHTTPClient(timeoutSeconds ...int) *http.Client {
	timeout := 600 * time.Second
	if len(timeoutSeconds) > 0 && timeoutSeconds[0] > 0 {
		timeout = time.Duration(timeoutSeconds[0]) * time.Second
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}

	proxyAddr := GetProxyURL()
	if proxyAddr != "" {
		if strings.HasPrefix(proxyAddr, "http://") || strings.HasPrefix(proxyAddr, "socks5://") || strings.HasPrefix(proxyAddr, "socks5h://") {
			if parsedURL, err := url.Parse(proxyAddr); err == nil {
				transport.Proxy = http.ProxyURL(parsedURL)
			}
		}
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}
