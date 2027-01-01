package live

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"
)

// through is an address on this device that gives what a stream's does, and nothing beside that stream.
func through(stream string) (at string, end func(), err error) {
	u, err := url.Parse(stream)
	if err != nil {
		return "", nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	in := strings.TrimSuffix(path.Dir(u.Path), "/") + "/"
	to := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Scheme, r.Out.URL.Host, r.Out.Host = u.Scheme, u.Host, ""
	}}
	s := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := path.Clean(r.URL.Path); !strings.HasPrefix(p, in) || p != r.URL.Path {
			http.NotFound(w, r)
			return
		}
		to.ServeHTTP(w, r)
	})}
	go func() { _ = s.Serve(l) }()
	here := *u
	here.Scheme, here.Host, here.User = "http", l.Addr().String(), nil
	return here.String(), func() { _ = s.Close() }, nil
}
