package sftpserver

import (
	"testing"
)

func TestDefaultConfigIsDisabledAndValid(t *testing.T) {
	c, err := DefaultConfig().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if c.Enabled || c.Port != 2222 || c.MaxConnections != 100 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestExplicitSSHPortIsPreserved(t *testing.T) {
	c := DefaultConfig()
	c.Port = 22
	got, err := c.Normalize()
	if err != nil || got.Port != 22 {
		t.Fatalf("explicit port changed: %+v, %v", got, err)
	}
}
