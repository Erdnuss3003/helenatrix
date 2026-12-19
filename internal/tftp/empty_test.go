package tftp

import (
	"testing"
	"time"
)

func TestEmptyDownloadOptionCompatibility(t *testing.T) {
	for _, opts := range []map[string]string{{"tsize": "0"}, {"tsize": "0", "blksize": "1428"}} {
		got, err := negotiate(opts, 0, time.Second)
		if err != nil || got.options["tsize"] != "" || got.options["blksize"] != opts["blksize"] {
			t.Fatalf("%v %v", got, err)
		}
	}
}
