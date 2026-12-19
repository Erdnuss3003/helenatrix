package ftpserver

import (
	"strings"
	"testing"
)

func FuzzSplitCommand(f *testing.F) {
	f.Add("USER demo")
	f.Add("  stor firmware.bin  ")
	f.Add("AUTH TLS")
	f.Add("\x00\r\n")
	f.Fuzz(func(t *testing.T, line string) {
		command, argument := splitCommand(line)
		if command != strings.ToUpper(command) {
			t.Fatalf("command is not canonical: %q", command)
		}
		if strings.ContainsAny(command, " \t\r\n") {
			t.Fatalf("command contains whitespace: %q", command)
		}
		if argument != strings.TrimSpace(argument) {
			t.Fatalf("argument contains surrounding whitespace: %q", argument)
		}
	})
}
