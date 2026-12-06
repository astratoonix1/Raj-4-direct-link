package main

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"
)

// startKeepAlive pings our own public /healthz every few minutes so that
// Koyeb's free instance doesn't scale to zero after ~1 hour without traffic.
// URL comes from KEEPALIVE_URL, else Koyeb's KOYEB_PUBLIC_DOMAIN.
// Set KEEPALIVE=0 to disable.
func startKeepAlive(ctx context.Context) {
	if os.Getenv("KEEPALIVE") == "0" {
		return
	}
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("KEEPALIVE_URL")), "/")
	if u == "" {
		if d := strings.TrimSpace(os.Getenv("KOYEB_PUBLIC_DOMAIN")); d != "" {
			u = "https://" + d
		}
	}
	if u == "" {
		return
	}
	if !strings.HasPrefix(u, "http") {
		u = "https://" + u
	}
	go func() {
		cl := &http.Client{Timeout: 15 * time.Second}
		t := time.NewTicker(4 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if r, err := http.NewRequestWithContext(ctx, "GET", u+"/healthz", nil); err == nil {
					r.Header.Set("User-Agent", "nx-keepalive")
					if resp, err := cl.Do(r); err == nil {
						resp.Body.Close()
					}
				}
			}
		}
	}()
}
