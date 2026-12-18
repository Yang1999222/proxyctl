package api

import (
	"fmt"
	"net/url"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func exitDelayPath(st store.Store) string {
	name, err := compiler.ExitProxyName(st)
	if err != nil {
		name = compiler.ExitHopName(len(st.RouteHops))
	}
	enc := url.PathEscape(name)
	return fmt.Sprintf("/proxies/%s/delay?timeout=5000&url=https://www.gstatic.com/generate_204", enc)
}