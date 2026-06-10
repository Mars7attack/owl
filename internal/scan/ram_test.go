package scan

import "testing"

// A small process forest:
//
//	1 (init)
//	└─ 100 next-server      (50 MB)
//	   ├─ 101 worker        (30 MB)
//	   └─ 102 worker        (40 MB)
//	      └─ 103 grandchild (10 MB)
//	200 python3 (standalone, 20 MB)
const psTreeFixture = `  100     1  51200
  101   100  30720
  102   100  40960
  103   102  10240
  200     1  20480
`

func TestParseProcTree(t *testing.T) {
	rss, children := parseProcTree(psTreeFixture)

	if rss[100] != 51200*1024 {
		t.Errorf("rss[100] = %d, want %d", rss[100], 51200*1024)
	}
	if got := children[100]; len(got) != 2 {
		t.Errorf("children[100] = %v, want 2 entries", got)
	}
	if got := children[102]; len(got) != 1 || got[0] != 103 {
		t.Errorf("children[102] = %v, want [103]", got)
	}
}

func TestSubtreeRSS(t *testing.T) {
	rss, children := parseProcTree(psTreeFixture)

	// next-server subtree: 100 + 101 + 102 + 103 = 51200+30720+40960+10240 KB.
	wantKB := uint64(51200 + 30720 + 40960 + 10240)
	if got := subtreeRSS(100, rss, children); got != wantKB*1024 {
		t.Errorf("subtreeRSS(100) = %d, want %d", got, wantKB*1024)
	}
	// A leaf process is just itself.
	if got := subtreeRSS(200, rss, children); got != 20480*1024 {
		t.Errorf("subtreeRSS(200) = %d, want %d", got, 20480*1024)
	}
	// An unknown PID sums to nothing.
	if got := subtreeRSS(999, rss, children); got != 0 {
		t.Errorf("subtreeRSS(999) = %d, want 0", got)
	}
}

func TestSubtreeRSSHandlesCycle(t *testing.T) {
	// Pathological: 1→2 and 2→1. The visited set must keep the walk finite.
	rss := map[int]uint64{1: 1000, 2: 2000}
	children := map[int][]int{1: {2}, 2: {1}}
	if got := subtreeRSS(1, rss, children); got != 3000 {
		t.Errorf("subtreeRSS with cycle = %d, want 3000 (each counted once)", got)
	}
}

func TestHumanizeRAM(t *testing.T) {
	cases := []struct {
		bytes uint64
		want  string
	}{
		{0, ""},
		{340 * 1024 * 1024, "340M"},
		{1536 * 1024 * 1024, "1.5G"},
	}
	for _, c := range cases {
		if got := HumanizeRAM(c.bytes); got != c.want {
			t.Errorf("HumanizeRAM(%d) = %q, want %q", c.bytes, got, c.want)
		}
	}
}
