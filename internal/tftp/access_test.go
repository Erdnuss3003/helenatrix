package tftp

import (
	"io"
	"log"
	"net"
	"testing"
	"time"
)

func TestAccessPolicyDefaultsAndOrderedRules(t *testing.T) {
	tests := []struct {
		name          string
		defaultAction string
		rules         []AccessRule
		ip            string
		direction     string
		allowed       bool
	}{
		{name: "empty policy remains compatible", ip: "203.0.113.10", direction: "download", allowed: true},
		{name: "deny by default", defaultAction: "deny", ip: "203.0.113.10", direction: "upload", allowed: false},
		{name: "legacy rule applies both", defaultAction: "deny", rules: []AccessRule{{Action: "allow", Network: "198.51.100.0/24"}}, ip: "198.51.100.4", direction: "upload", allowed: true},
		{name: "download rule skipped for upload", defaultAction: "deny", rules: []AccessRule{{Action: "allow", Network: "198.51.100.0/24", Direction: "download"}}, ip: "198.51.100.4", direction: "upload", allowed: false},
		{name: "upload deny skipped for download", defaultAction: "allow", rules: []AccessRule{{Action: "deny", Network: "198.51.100.0/24", Direction: "upload"}}, ip: "198.51.100.4", direction: "download", allowed: true},
		{name: "first matching direction wins", defaultAction: "deny", rules: []AccessRule{{Action: "deny", Network: "198.51.100.4", Direction: "download"}, {Action: "allow", Network: "198.51.100.0/24", Direction: "both"}}, ip: "198.51.100.4", direction: "download", allowed: false},
		{name: "IPv6 exact address", defaultAction: "deny", rules: []AccessRule{{Action: "allow", Network: "2001:db8::1", Direction: "both"}}, ip: "2001:db8::1", direction: "download", allowed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server, err := NewServer(Config{
				Address: "127.0.0.1:0", Root: t.TempDir(), Timeout: time.Second, Retries: 1, MaxTransfers: 1,
				AccessDefault: test.defaultAction, AccessRules: test.rules, Logger: log.New(io.Discard, "", 0),
			})
			if err != nil {
				t.Fatal(err)
			}
			if allowed := server.clientAllowed(net.ParseIP(test.ip), test.direction); allowed != test.allowed {
				t.Fatalf("clientAllowed(%s) = %v, want %v", test.ip, allowed, test.allowed)
			}
		})
	}
}

func TestNormalizeAccessPolicy(t *testing.T) {
	defaultAction, rules, err := NormalizeAccessPolicy(" DENY ", []AccessRule{{Action: " ALLOW ", Network: "192.0.2.7", Description: " Testgerät "}})
	if err != nil {
		t.Fatal(err)
	}
	if defaultAction != "deny" || len(rules) != 1 || rules[0].Network != "192.0.2.7/32" || rules[0].Description != "Testgerät" || rules[0].Direction != "both" {
		t.Fatalf("unexpected normalized policy: default=%q rules=%+v", defaultAction, rules)
	}

	invalid := []struct {
		defaultAction string
		rules         []AccessRule
	}{
		{defaultAction: "drop"},
		{rules: []AccessRule{{Action: "permit", Network: "192.0.2.1"}}},
		{rules: []AccessRule{{Action: "allow", Network: "not-an-ip"}}},
		{rules: []AccessRule{{Action: "allow", Network: "192.0.2.1", Direction: "read"}}},
	}
	for _, test := range invalid {
		if _, _, err := NormalizeAccessPolicy(test.defaultAction, test.rules); err == nil {
			t.Fatalf("expected validation error for default=%q rules=%+v", test.defaultAction, test.rules)
		}
	}
}

func TestApplyRuntimeConfigUpdatesAccessPolicy(t *testing.T) {
	server, err := NewServer(Config{Address: "127.0.0.1:0", Root: t.TempDir(), Timeout: time.Second, Retries: 1, MaxTransfers: 1, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	err = server.ApplyRuntimeConfig(RuntimeConfig{
		Address: "127.0.0.1:0", Timeout: time.Second, Retries: 1, MaxTransfers: 1,
		AccessDefault: "deny", AccessRules: []AccessRule{{Action: "allow", Network: "127.0.0.1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !server.clientAllowed(net.ParseIP("127.0.0.1"), "download") || server.clientAllowed(net.ParseIP("192.0.2.1"), "upload") {
		t.Fatal("updated access policy was not applied")
	}
	runtime := server.RuntimeConfig()
	if runtime.AccessDefault != "deny" || len(runtime.AccessRules) != 1 || runtime.AccessRules[0].Network != "127.0.0.1/32" {
		t.Fatalf("unexpected runtime policy: %+v", runtime)
	}
}
