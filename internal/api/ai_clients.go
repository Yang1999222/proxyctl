package api

import (
	"net/http"

	"github.com/Yang1999222/proxyctl/internal/clientscan"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func (s *Server) handleAIClientsScan(w http.ResponseWriter, _ *http.Request) {
	clients := clientscan.Scan()
	if e, err := openEnv(); err == nil {
		if st, err := e.loadStore(); err == nil {
			attachLinkedAccountNames(clients, st)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"clients": clients,
	})
}

func attachLinkedAccountNames(clients []clientscan.Client, st store.Store) {
	byMethod := map[string][]string{}
	for _, a := range st.AIAccounts {
		name := a.Name
		if name == "" {
			continue
		}
		switch a.LaunchMethod {
		case store.AIAccountLaunchClaudeDesktop:
			byMethod[clientscan.ClientClaudeDesktop] = append(byMethod[clientscan.ClientClaudeDesktop], name)
		case store.AIAccountLaunchClaudeCode:
			byMethod[clientscan.ClientClaudeCode] = append(byMethod[clientscan.ClientClaudeCode], name)
		default:
			byMethod[clientscan.ClientIsolatedBrowser] = append(byMethod[clientscan.ClientIsolatedBrowser], name)
		}
	}
	for i := range clients {
		clients[i].LinkedAccounts = byMethod[clients[i].ID]
	}
}
