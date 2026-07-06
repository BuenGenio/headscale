// Package acmedns publishes DNS-01 challenge records so tailscale clients can
// obtain Let's Encrypt certificates for their MagicDNS names via the control
// server's set-dns endpoint (anthill-extensions).
package acmedns

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// Writer publishes ACME DNS-01 challenge TXT records.
type Writer interface {
	// SetTXT creates a TXT record `name` with `value`, replacing any existing
	// TXT records with the same name.
	SetTXT(ctx context.Context, name, value string) error
}

const cloudflareAPI = "https://api.cloudflare.com/client/v4"

// Cloudflare is a Writer backed by the Cloudflare API.
type Cloudflare struct {
	token  string
	zone   string
	zoneID string
	hc     *http.Client
}

// NewCloudflare returns a Writer for the given registrable zone (e.g.
// "anthill.hk") using a Cloudflare API token with Zone:DNS:Edit.
func NewCloudflare(token, zone string) *Cloudflare {
	return &Cloudflare{
		token: token,
		zone:  strings.TrimSuffix(zone, "."),
		hc:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Cloudflare) do(ctx context.Context, method, path string, body, out any) error {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, cloudflareAPI+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var env struct {
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return fmt.Errorf("decoding cloudflare response: %w", err)
	}
	if !env.Success {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			msgs = append(msgs, e.Message)
		}
		return fmt.Errorf("cloudflare api error: %s", strings.Join(msgs, "; "))
	}
	if out != nil && len(env.Result) > 0 {
		return json.Unmarshal(env.Result, out)
	}

	return nil
}

func (c *Cloudflare) ensureZoneID(ctx context.Context) error {
	if c.zoneID != "" {
		return nil
	}
	var zones []struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodGet, "/zones?name="+c.zone, nil, &zones); err != nil {
		return err
	}
	if len(zones) == 0 {
		return fmt.Errorf("cloudflare zone %q not found (check token scope)", c.zone)
	}
	c.zoneID = zones[0].ID

	return nil
}

// SetTXT implements Writer.
func (c *Cloudflare) SetTXT(ctx context.Context, name, value string) error {
	if err := c.ensureZoneID(ctx); err != nil {
		return err
	}
	name = strings.TrimSuffix(name, ".")

	// Replace any existing TXT records for this exact name so challenges don't
	// accumulate across renewals.
	var existing []struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodGet,
		fmt.Sprintf("/zones/%s/dns_records?type=TXT&name=%s", c.zoneID, name),
		nil, &existing,
	); err != nil {
		return err
	}
	for _, r := range existing {
		_ = c.do(ctx, http.MethodDelete,
			fmt.Sprintf("/zones/%s/dns_records/%s", c.zoneID, r.ID), nil, nil)
	}

	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/zones/%s/dns_records", c.zoneID),
		map[string]any{"type": "TXT", "name": name, "content": value, "ttl": 60},
		nil,
	); err != nil {
		return err
	}

	// Block until the record is actually resolvable, so the client doesn't ask
	// Let's Encrypt to validate before the challenge has propagated (which marks
	// the ACME order invalid). We poll Cloudflare's own resolver, which reflects
	// CF-hosted records almost immediately.
	return waitForTXT(ctx, name, value)
}

// waitForTXT polls public DNS (1.1.1.1) until `name` has a TXT record equal to
// `value`, or the context/deadline expires.
func waitForTXT(ctx context.Context, name, value string) error {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, network, "1.1.1.1:53")
		},
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	for {
		txts, _ := resolver.LookupTXT(ctx, name)
		for _, t := range txts {
			if t == value {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for TXT %q to propagate", name)
		case <-time.After(2 * time.Second):
		}
	}
}

// ZoneFromBaseDomain derives a registrable zone from a MagicDNS base domain by
// taking the last two labels (e.g. "tail.anthill.hk" -> "anthill.hk"). Callers
// may override with an explicit zone in config.
func ZoneFromBaseDomain(base string) string {
	base = strings.TrimSuffix(base, ".")
	labels := strings.Split(base, ".")
	if len(labels) <= 2 {
		return base
	}
	return strings.Join(labels[len(labels)-2:], ".")
}
