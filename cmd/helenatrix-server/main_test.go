package main

import "testing"

func TestAuditIdentity(t *testing.T) {
	tests := []struct{ input, username, address string }{
		{"alice@192.0.2.5:4242", "alice", "192.0.2.5"},
		{"[2001:db8::1]:69", "", "2001:db8::1"},
		{"client-without-port", "", "client-without-port"},
	}
	for _, test := range tests {
		username, address := auditIdentity(test.input)
		if username != test.username || address != test.address {
			t.Fatalf("auditIdentity(%q) = %q, %q", test.input, username, address)
		}
	}
}
