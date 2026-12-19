package sftpserver

import (
	"testing"
)

func TestDefaultConfigIsDisabledAndValid(t *testing.T) {
	c, err := DefaultConfig().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if c.Enabled || c.Port != 22 || c.MaxConnections != 100 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}
