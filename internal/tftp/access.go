package tftp

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode/utf8"
)

const maxAccessRules = 256

// AccessRule is evaluated in list order. The first matching network decides
// whether a TFTP request is accepted.
type AccessRule struct {
	Action      string `json:"action" yaml:"action"`
	Network     string `json:"network" yaml:"network"`
	Description string `json:"description,omitempty" yaml:"name,omitempty"`
	Direction   string `json:"direction,omitempty" yaml:"direction,omitempty"`
}

type compiledAccessRule struct {
	allow     bool
	network   *net.IPNet
	direction string
}

func cloneAccessRules(rules []AccessRule) []AccessRule {
	cloned := make([]AccessRule, len(rules))
	copy(cloned, rules)
	return cloned
}

func NormalizeAccessPolicy(defaultAction string, rules []AccessRule) (string, []AccessRule, error) {
	defaultAction = strings.ToLower(strings.TrimSpace(defaultAction))
	if defaultAction == "" {
		defaultAction = "allow"
	}
	if defaultAction != "allow" && defaultAction != "deny" {
		return "", nil, errors.New("default access action must be allow or deny")
	}
	if len(rules) > maxAccessRules {
		return "", nil, fmt.Errorf("access policy cannot contain more than %d rules", maxAccessRules)
	}

	normalized := make([]AccessRule, 0, len(rules))
	for index, rule := range rules {
		action := strings.ToLower(strings.TrimSpace(rule.Action))
		if action != "allow" && action != "deny" {
			return "", nil, fmt.Errorf("access rule %d: action must be allow or deny", index+1)
		}
		network, err := normalizeNetwork(rule.Network)
		if err != nil {
			return "", nil, fmt.Errorf("access rule %d: %w", index+1, err)
		}
		description := strings.TrimSpace(rule.Description)
		if utf8.RuneCountInString(description) > 120 {
			return "", nil, fmt.Errorf("access rule %d: description cannot exceed 120 characters", index+1)
		}
		if strings.ContainsAny(description, "\r\n\x00") {
			return "", nil, fmt.Errorf("access rule %d: description contains invalid characters", index+1)
		}
		direction := strings.ToLower(strings.TrimSpace(rule.Direction))
		if direction == "" {
			direction = "both"
		}
		if direction != "download" && direction != "upload" && direction != "both" {
			return "", nil, fmt.Errorf("access rule %d: direction must be download, upload, or both", index+1)
		}
		normalized = append(normalized, AccessRule{Action: action, Network: network, Description: description, Direction: direction})
	}
	return defaultAction, normalized, nil
}

func normalizeNetwork(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("IP address or CIDR network is required")
	}
	if ip := net.ParseIP(value); ip != nil {
		if ipv4 := ip.To4(); ipv4 != nil {
			return ipv4.String() + "/32", nil
		}
		return ip.String() + "/128", nil
	}
	_, network, err := net.ParseCIDR(value)
	if err != nil {
		return "", errors.New("network must be a valid IP address or CIDR network")
	}
	return network.String(), nil
}

func compileAccessPolicy(defaultAction string, rules []AccessRule) (bool, []AccessRule, []compiledAccessRule, error) {
	defaultAction, normalized, err := NormalizeAccessPolicy(defaultAction, rules)
	if err != nil {
		return false, nil, nil, err
	}
	compiled := make([]compiledAccessRule, 0, len(normalized))
	for _, rule := range normalized {
		_, network, _ := net.ParseCIDR(rule.Network)
		compiled = append(compiled, compiledAccessRule{allow: rule.Action == "allow", network: network, direction: rule.Direction})
	}
	return defaultAction == "allow", normalized, compiled, nil
}
