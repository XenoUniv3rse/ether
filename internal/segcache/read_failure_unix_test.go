//go:build darwin || linux

package segcache

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPinnedSegmentsSurviveDescriptorExhaustion(t *testing.T) {
	// A subprocess keeps the temporary descriptor limit isolated.
	const child = "ETHERCACHE_TEST_DESCRIPTOR_LIMIT"
	if os.Getenv(child) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPinnedSegmentsSurviveDescriptorExhaustion$")
		cmd.Env = append(os.Environ(), child+"=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cache test subprocess: %v\n%s", err, output)
		}
		return
	}

	dir := t.TempDir()
	c := openT(t, dir, 0)
	const id = "pinned"
	for slot := range 3 {
		mustPut(t, c, id, slot, []byte("saved"))
	}
	if err := c.Pin(id, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = openT(t, dir, 0)
	for slot := range 2 {
		if !c.Has(id, slot) {
			t.Fatalf("slot %d missing after reopen", slot)
		}
	}

	var original unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &original); err != nil {
		t.Fatal(err)
	}
	limited := original
	limited.Cur = 0
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &limited); err != nil {
		t.Fatal(err)
	}
	_, getOK := c.Get(id, 0)
	_, _, peekOK := c.Peek(id, 1, 1)
	discovered := c.Has(id, 2)
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &original); err != nil {
		t.Fatal(err)
	}
	if getOK || peekOK || discovered {
		t.Fatal("cache read succeeded during descriptor exhaustion")
	}
	if r := c.rels[id]; r == nil || r.segs[0] == nil || r.segs[1] == nil {
		t.Fatal("cache index lost entries after transient reads")
	}
	for slot := range 3 {
		if data, ok := c.Get(id, slot); !ok || string(data) != "saved" {
			t.Errorf("slot %d after descriptor recovery = %q, hit %v", slot, data, ok)
		}
	}
}
