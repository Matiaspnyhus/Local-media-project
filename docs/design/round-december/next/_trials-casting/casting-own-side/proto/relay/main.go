// relay stands between a TV and the program and writes down what is asked
// and what is answered.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var secret = regexp.MustCompile(`[0-9a-f]{32}`)

func main() {
	listen := flag.String("listen", ":18394", "")
	to := flag.String("to", "http://127.0.0.1:18392", "")
	flag.Parse()
	u, _ := url.Parse(*to)
	p := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(u); r.Out.Host = r.In.Host }}
	p.ModifyResponse = func(r *http.Response) error {
		var h []string
		for k, v := range r.Request.Header {
			if k != "X-Forwarded-For" && k != "Accept-Encoding" {
				h = append(h, k+": "+strings.Join(v, ", "))
			}
		}
		sort.Strings(h)
		fmt.Printf("%s %s [%s] -> %d, length %d, %s\n", r.Request.Method, secret.ReplaceAllString(r.Request.URL.Path, "..."), strings.Join(h, "; "), r.StatusCode, r.ContentLength, r.Header.Get("Content-Type"))
		return nil
	}
	log.Fatal(http.ListenAndServe(*listen, p))
}
