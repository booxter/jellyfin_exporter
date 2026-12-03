// Copyright 2010 Rebel Media
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !noplaying

package collector

import (
	"log/slog"
	"net/netip"
	"strings"
	"sync"

	"github.com/rebelcore/jellyfin_exporter/collector/utils"
)

type networkConfiguration struct {
	LocalNetworkSubnets []string
	EnableIPv4          bool
	EnableIPv6          bool
}

// Jellyfin accepts CIDRs and individual hosts. An unspecified host matches
// the entire address family.
func subnetPrefix(subnet string) (netip.Prefix, error) {
	if strings.Contains(subnet, "/") {
		return netip.ParsePrefix(subnet)
	}
	host, err := netip.ParseAddr(subnet)
	if err != nil {
		return netip.Prefix{}, err
	}
	bits := host.BitLen()
	if host.IsUnspecified() {
		bits = 0
	}
	return netip.PrefixFrom(host, bits), nil
}

func (network networkConfiguration) isRemote(address netip.Addr) bool {
	address = address.Unmap().WithZone("")
	if !address.IsValid() || address.IsUnspecified() || address.IsLoopback() {
		return false
	}
	if !network.EnableIPv4 && !network.EnableIPv6 {
		return false
	}

	var hasIncludes, included, excluded bool
	for _, entry := range network.LocalNetworkSubnets {
		subnet, negated := strings.CutPrefix(strings.TrimSpace(entry), "!")
		prefix, err := subnetPrefix(subnet)
		if err != nil {
			// An unrecognized network makes the policy estimate ambiguous.
			return false
		}
		if negated {
			excluded = excluded || prefix.Contains(address)
		} else {
			hasIncludes = true
			included = included || prefix.Contains(address)
		}
	}
	if !hasIncludes {
		if address.Is4() {
			included = network.EnableIPv4 && address.IsPrivate()
		} else {
			included = network.EnableIPv6 && (address.IsPrivate() || address.IsLinkLocalUnicast())
		}
	}
	return !included || excluded
}

// Each endpoint is read at most once per scrape, and only when needed.
func scrapeValue[T any](url, token, path string, logger *slog.Logger) func() T {
	return sync.OnceValue(func() T {
		value, err := getJellyfinJSON[T](url+path, token)
		if err != nil {
			logger.Warn("Cannot estimate remote playback bitrate", "path", path, "error", err)
			var zero T
			return zero
		}
		return value
	})
}

func remoteBitrateLimit(url, token string, logger *slog.Logger) func(utils.JellyfinSession) int64 {
	network := scrapeValue[networkConfiguration](url, token, "/System/Configuration/network", logger)
	users := scrapeValue[[]JellyfinUser](url, token, "/Users", logger)
	server := scrapeValue[struct{ RemoteClientBitrateLimit int64 }](url, token, "/System/Configuration", logger)

	return func(session utils.JellyfinSession) int64 {
		address, err := netip.ParseAddr(session.RemoteEndPoint)
		if err != nil {
			endpoint, err := netip.ParseAddrPort(session.RemoteEndPoint)
			if err != nil {
				return 0
			}
			address = endpoint.Addr()
		}
		if !network().isRemote(address) {
			return 0
		}
		for _, user := range users() {
			if user.Id != session.UserId || user.Policy.RemoteClientBitrateLimit == nil {
				continue
			}
			if limit := *user.Policy.RemoteClientBitrateLimit; limit > 0 {
				return limit
			}
			return server().RemoteClientBitrateLimit
		}
		return 0
	}
}
