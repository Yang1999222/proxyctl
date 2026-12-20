package api

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	benchmarkBandwidthBytes = 512 << 10
	maxTopBandwidthN        = 5
	cloudflareSpeedSample   = "https://speed.cloudflare.com/__down?bytes=524288"
)

var (
	benchmarkApplyStore       = func(e env, st store.Store) (bool, error) { return e.applyStoreConfig(st) }
	benchmarkSampleThroughput = probe.SampleThroughputMBps
	benchmarkCoreAlive        = func(e env) bool {
		ctrl := core.NewController(e.sock)
		return core.Inspect(e.pid, ctrl).ControllerAlive
	}
	benchmarkRouteMu sync.Mutex
)

type routeSnapshot struct {
	Selected      string
	RouteHops     []store.RouteHop
	ActiveChainID string
}

func snapshotRoute(st store.Store) routeSnapshot {
	return routeSnapshot{
		Selected:      st.Selected,
		RouteHops:     append([]store.RouteHop(nil), st.RouteHops...),
		ActiveChainID: st.ActiveChainID,
	}
}

func restoreRoute(st *store.Store, snap routeSnapshot) {
	st.Selected = snap.Selected
	st.RouteHops = append([]store.RouteHop(nil), snap.RouteHops...)
	st.ActiveChainID = snap.ActiveChainID
}

func authenticatedLoopbackProxy(proxyURL string) error {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return fmt.Errorf("缺少本机认证代理，拒绝直连采样")
	}
	u, err := url.Parse(proxyURL)
	if err != nil {
		return fmt.Errorf("本机代理地址无效")
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("带宽采样只允许本机回环代理")
	}
	if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() {
		return fmt.Errorf("带宽采样只允许本机回环代理")
	}
	if u.User == nil || u.User.Username() == "" {
		return fmt.Errorf("本机代理缺少认证，拒绝采样")
	}
	return nil
}

func sampleViaAuthenticatedProxy(ctx context.Context, proxyURL string) (float64, error) {
	if err := authenticatedLoopbackProxy(proxyURL); err != nil {
		return 0, err
	}
	speed, _, err := benchmarkSampleThroughput(ctx, proxyURL, cloudflareSpeedSample, benchmarkBandwidthBytes)
	return speed, err
}

func sourceFilterForBenchmark(scope, sourceID string) string {
	switch scope {
	case "source", "source_id":
		return sourceID
	default:
		return ""
	}
}

func probeResidentialHop(ctx context.Context, st store.Store, hop int) map[string]any {
	out := map[string]any{"hop": hop, "ok": false}
	if !st.AdvancedFeatures {
		out["error"] = "advanced disabled"
		return out
	}
	if hop < 1 || hop > store.ResidentialSlotCount {
		out["error"] = "invalid hop"
		return out
	}
	res := st.Residential
	if len(res.Slots) == 0 {
		res = store.DefaultResidentialSlots()
	}
	var slot *store.ResidentialSlot
	for i := range res.Slots {
		if res.Slots[i].Index == hop {
			slot = &res.Slots[i]
			break
		}
	}
	if slot == nil {
		out["error"] = "slot missing"
		return out
	}
	host, port, err := store.ResidentialSlotHostPort(*slot)
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	d, err := probe.TCP(ctx, host, port)
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	ms := int(d / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	out["ok"] = true
	out["delay_ms"] = ms
	out["method"] = "tcp"
	return out
}

func sampleSelectedBandwidth(ctx context.Context, e env, st store.Store) (speedMB float64, sampled bool, note string) {
	benchmarkRouteMu.Lock()
	defer benchmarkRouteMu.Unlock()
	if !benchmarkCoreAlive(e) {
		return 0, false, "core_not_running"
	}
	if st.Selected == "" {
		return 0, false, "no_selected_exit"
	}
	subCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	speed, err := sampleViaAuthenticatedProxy(subCtx, st.ProxyURLH())
	if err != nil {
		return 0, false, "bandwidth_sample_failed:" + err.Error()
	}
	return round2(speed), true, "sampled_selected_exit"
}

func applyBandwidthToRows(rows []map[string]any, selectedID string, speed float64) {
	if selectedID == "" || speed <= 0 {
		return
	}
	for _, row := range rows {
		if row["node_id"] == selectedID {
			row["speed_mb_s"] = speed
			break
		}
	}
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

type bandwidthTopStats struct {
	Sampled     int
	ReloadCount int
	Note        string
	Todo        bool
}

func pickTopBandwidthRelayIDs(rows []map[string]any, exitID string, topN int, requireResOK bool) []string {
	if topN < 1 {
		return nil
	}
	exitID = strings.TrimSpace(exitID)
	seen := map[string]bool{}
	var ids []string
	for _, row := range rows {
		id, _ := row["node_id"].(string)
		id = strings.TrimSpace(id)
		if id == "" || id == exitID || seen[id] {
			continue
		}
		if ok, _ := row["direct_ok"].(bool); !ok {
			continue
		}
		if requireResOK {
			if ok, _ := row["res_ok"].(bool); !ok {
				continue
			}
		}
		seen[id] = true
		ids = append(ids, id)
		if len(ids) >= topN {
			break
		}
	}
	return ids
}

// sampleTopRelayBandwidth reloads Mihomo once per relay (transit+exit) then restores the prior route.
// Store on disk is not mutated; only in-memory route is temporarily changed for core reload.
func sampleTopRelayBandwidth(ctx context.Context, e env, st *store.Store, rows []map[string]any, topN int, requireResOK bool) bandwidthTopStats {
	stats := bandwidthTopStats{Note: "top_bandwidth_pending", Todo: true}
	benchmarkRouteMu.Lock()
	defer benchmarkRouteMu.Unlock()
	if !benchmarkCoreAlive(e) {
		stats.Note = "core_not_running"
		return stats
	}
	exitID := strings.TrimSpace(st.Selected)
	if exitID == "" {
		stats.Note = "no_selected_exit"
		return stats
	}
	if topN > maxTopBandwidthN {
		topN = maxTopBandwidthN
	}
	relayIDs := pickTopBandwidthRelayIDs(rows, exitID, topN, requireResOK)
	if len(relayIDs) == 0 {
		stats.Note = "no_relay_candidates"
		return stats
	}

	orig := snapshotRoute(*st)
	needRestore := false
	defer func() {
		if !needRestore {
			return
		}
		restoreRoute(st, orig)
		if _, err := benchmarkApplyStore(e, *st); err != nil {
			stats.Note = "restore_route_failed:" + err.Error()
			stats.Todo = true
			return
		}
		stats.ReloadCount++
	}()

	proxy := st.ProxyURLH()
	if err := authenticatedLoopbackProxy(proxy); err != nil {
		stats.Note = "bandwidth_sample_failed:" + err.Error()
		return stats
	}
	for _, relayID := range relayIDs {
		if err := ctx.Err(); err != nil {
			stats.Note = "bandwidth_cancelled"
			return stats
		}
		if err := st.SetRoute(relayID, exitID); err != nil {
			continue
		}
		reloaded, err := benchmarkApplyStore(e, *st)
		if err != nil {
			stats.Note = "bandwidth_reload_failed:" + err.Error()
			return stats
		}
		needRestore = true
		if reloaded {
			stats.ReloadCount++
		}
		subCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		speed, err := sampleViaAuthenticatedProxy(subCtx, proxy)
		cancel()
		if err != nil {
			continue
		}
		applyBandwidthToRows(rows, relayID, round2(speed))
		stats.Sampled++
	}

	if stats.Sampled > 0 {
		stats.Note = "sampled_top_relays"
		stats.Todo = false
	} else if stats.Note == "top_bandwidth_pending" {
		stats.Note = "bandwidth_sample_failed:all_candidates"
	}
	return stats
}
