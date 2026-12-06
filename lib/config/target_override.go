package config

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"ehang.io/nps/lib/common"
)

type targetOverrideKey struct {
	network string
	host    string
}

// TargetOverride looks up the original Host from an NPS Link.
func (c *Config) TargetOverride(network, host string) (string, bool) {
	if c == nil {
		return "", false
	}
	target, ok := c.targetOverrides[targetOverrideKey{network: network, host: host}]
	return target, ok
}

func (c *Config) addTargetOverride(section, content string) (bool, error) {
	values := make(map[string]string)
	var network, duplicateKey string
	for _, line := range splitStr(content) {
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "mode", "match_addr", "target_addr":
			if _, exists := values[key]; exists && duplicateKey == "" {
				duplicateKey = key
			}
			values[key] = value
		}
		if key == "mode" {
			switch value {
			case "tcp_override":
				network = common.CONN_TCP
			case "udp_override":
				network = common.CONN_UDP
			}
		}
	}
	if network == "" {
		return false, nil
	}
	if duplicateKey != "" {
		return true, fmt.Errorf("%s: duplicate %s", section, duplicateKey)
	}
	for _, key := range []string{"match_addr", "target_addr"} {
		if values[key] == "" {
			return true, fmt.Errorf("%s: %s is required", section, key)
		}
		if !validOverrideAddress(values[key]) {
			return true, fmt.Errorf("%s: invalid %s %q (expected one address with a port from 1 to 65535)", section, key, values[key])
		}
	}
	override := targetOverrideKey{network: network, host: values["match_addr"]}
	if _, exists := c.targetOverrides[override]; exists {
		return true, fmt.Errorf("%s: duplicate %s override for match_addr %q", section, network, override.host)
	}
	if c.targetOverrides == nil {
		c.targetOverrides = make(map[targetOverrideKey]string)
	}
	c.targetOverrides[override] = values["target_addr"]
	return true, nil
}

var overrideHostnameLabel = regexp.MustCompile(`(?i)^[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?$`)

func validOverrideAddress(address string) bool {
	host, port, err := net.SplitHostPort(common.FormatAddress(address))
	if err != nil || strings.Trim(port, "0123456789") != "" {
		return false
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is6() == strings.HasPrefix(address, "[")
	}
	name := strings.TrimSuffix(host, ".")
	if strings.HasPrefix(address, "[") || len(name) > 253 || strings.Trim(name, "0123456789.") == "" {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !overrideHostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}
