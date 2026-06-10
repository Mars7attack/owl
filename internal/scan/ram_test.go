package scan

import "testing"

func TestParseTopMem(t *testing.T) {
	// A trimmed `top -l 1 -stats pid,mem` capture: header block, the column
	// header, then rows with mixed K/M/G units.
	const fixture = `Processes: 437 total, 2 running
PhysMem: 7608M used (1337M wired, 3006M compressor), 85M unused.

PID    MEM
69468  2132M
68782  34M
5264   8322K
99572  1.5G
garbage line
`
	mem := parseTopMem(fixture)

	if mem[69468] != 2132*1024*1024 {
		t.Errorf("mem[69468] = %d, want %d", mem[69468], 2132*1024*1024)
	}
	if mem[68782] != 34*1024*1024 {
		t.Errorf("mem[68782] = %d, want %d", mem[68782], 34*1024*1024)
	}
	if mem[5264] != 8322*1024 {
		t.Errorf("mem[5264] = %d, want %d", mem[5264], 8322*1024)
	}
	if mem[99572] != uint64(1.5*1024*1024*1024) {
		t.Errorf("mem[99572] = %d, want %d", mem[99572], uint64(1.5*1024*1024*1024))
	}
}

func TestParseTopSize(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
	}{
		{"2132M", 2132 * 1024 * 1024},
		{"8322K", 8322 * 1024},
		{"1.5G", uint64(1.5 * 1024 * 1024 * 1024)},
		{"512B", 512},
		{"0B", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := parseTopSize(c.in); got != c.want {
			t.Errorf("parseTopSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// A small process forest for the tree / subtree tests:
//
//	100 next-server
//	├─ 101 worker
//	└─ 102 worker
//	   └─ 103 grandchild
//	200 python3 (standalone)
const psParentsFixture = `  100     1
  101   100
  102   100
  103   102
  200     1
`

func TestParseProcParents(t *testing.T) {
	children := parseProcParents(psParentsFixture)
	if got := children[100]; len(got) != 2 {
		t.Errorf("children[100] = %v, want 2 entries", got)
	}
	if got := children[102]; len(got) != 1 || got[0] != 103 {
		t.Errorf("children[102] = %v, want [103]", got)
	}
}

func TestSubtreeMem(t *testing.T) {
	children := parseProcParents(psParentsFixture)
	mem := map[int]uint64{
		100: 500 * 1024 * 1024,
		101: 100 * 1024 * 1024,
		102: 200 * 1024 * 1024,
		103: 50 * 1024 * 1024,
		200: 80 * 1024 * 1024,
	}

	// next-server subtree: 100 + 101 + 102 + 103 = 850 MB.
	if got := subtreeMem(100, mem, children); got != 850*1024*1024 {
		t.Errorf("subtreeMem(100) = %d, want %d", got, 850*1024*1024)
	}
	// A leaf process is just itself.
	if got := subtreeMem(200, mem, children); got != 80*1024*1024 {
		t.Errorf("subtreeMem(200) = %d, want %d", got, 80*1024*1024)
	}
	// An unknown PID sums to nothing.
	if got := subtreeMem(999, mem, children); got != 0 {
		t.Errorf("subtreeMem(999) = %d, want 0", got)
	}
}

func TestSubtreeMemHandlesCycle(t *testing.T) {
	// Pathological: 1→2 and 2→1. The visited set must keep the walk finite.
	mem := map[int]uint64{1: 1000, 2: 2000}
	children := map[int][]int{1: {2}, 2: {1}}
	if got := subtreeMem(1, mem, children); got != 3000 {
		t.Errorf("subtreeMem with cycle = %d, want 3000 (each counted once)", got)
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
