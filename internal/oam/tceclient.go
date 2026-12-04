package oam

import (
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/trace"
)

// tceClient is the TCE as the OAM knows it: the API that it reads the
// trace files from (internal/tce), and the host that the nodes send the
// files to.
type tceClient struct {
	base string
	http *http.Client
	// host is the host of the URL of the API, which the nodes reach on
	// port 21 to send the files over FTP.
	host string
	// addr is the host when the URL names it by an IP address.
	addr netip.Addr
}

func newTCEClient(base string, httpClient *http.Client) (*tceClient, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("oam: TCE %q is not an http or https URL", base)
	}
	c := &tceClient{base: strings.TrimSuffix(base, "/"), http: httpClient, host: u.Hostname()}
	if a, err := netip.ParseAddr(c.host); err == nil {
		if c.addr, err = trace.CollectionEntityAddress(a); err != nil {
			return nil, fmt.Errorf("oam: TCE %q: the address %v", base, err)
		}
	}
	return c, nil
}
