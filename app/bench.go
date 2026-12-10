package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ---------- benchmark ----------

type benchResult struct {
	Date         time.Time
	Profile      string
	CPU1, CPUN   float64 // MB/s hashed (single / all threads)
	RAM          float64 // GB/s copied
	DiskW, DiskR float64 // MB/s
	Score        int
}

// Reference machine (Ryzen 5 5600G, DDR4-3200, NVMe) = 1000 points.
var benchRef = benchResult{CPU1: 1800, CPUN: 9500, RAM: 14, DiskW: 1500, DiskR: 2500}

func benchScore(r benchResult) int {
	parts := []struct{ v, ref, w float64 }{
		{r.CPU1, benchRef.CPU1, .3}, {r.CPUN, benchRef.CPUN, .3}, {r.RAM, benchRef.RAM, .2},
		{r.DiskW, benchRef.DiskW, .1}, {r.DiskR, benchRef.DiskR, .1},
	}
	logSum := 0.0
	for _, p := range parts {
		logSum += p.w * math.Log(math.Max(p.v, 1e-3)/p.ref)
	}
	return int(math.Round(1000 * math.Exp(logSum)))
}

func benchCPU(d time.Duration, threads int) float64 {
	var total atomic.Int64
	var wg sync.WaitGroup
	stop := time.Now().Add(d)
	for t := 0; t < threads; t++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 64<<10)
			n := int64(0)
			for time.Now().Before(stop) {
				for i := 0; i < 16; i++ {
					sum := sha256.Sum256(buf)
					buf[0] = sum[0]
				}
				n += 16 * int64(len(buf))
			}
			total.Add(n)
		}()
	}
	wg.Wait()
	return float64(total.Load()) / d.Seconds() / (1 << 20)
}

func benchRAM(d time.Duration) float64 {
	const size = 128 << 20
	a, b := make([]byte, size), make([]byte, size)
	for i := range a {
		a[i] = byte(i)
	}
	start := time.Now()
	n := 0
	for time.Since(start) < d {
		copy(b, a)
		a, b = b, a
		n++
	}
	return float64(n) * size / time.Since(start).Seconds() / (1 << 30)
}

func benchDisk(dir string, size int) (w, r float64) {
	p := filepath.Join(dir, "ardent-bench.tmp")
	defer os.Remove(p)
	buf := make([]byte, 4<<20)
	for i := range buf {
		buf[i] = byte(i * 7)
	}
	f, err := os.Create(p)
	if err != nil {
		return 0, 0
	}
	start := time.Now()
	for written := 0; written < size; written += len(buf) {
		if _, err := f.Write(buf); err != nil {
			f.Close()
			return 0, 0
		}
	}
	f.Sync()
	w = float64(size) / time.Since(start).Seconds() / (1 << 20)
	f.Close()
	f, err = os.Open(p)
	if err != nil {
		return w, 0
	}
	defer f.Close()
	start = time.Now()
	for {
		if _, err := f.Read(buf); err != nil {
			break
		}
	}
	// shortcut: read speed includes Windows' file cache, so it is optimistic; fine for before/after comparisons.
	r = float64(size) / time.Since(start).Seconds() / (1 << 20)
	return
}

// runBench runs every test; progress(step, 0..1) is called between steps.
func runBench(stepDur time.Duration, diskDir string, diskSize int, progress func(string, float64)) benchResult {
	var r benchResult
	progress("Processeur (1 cœur)", 0)
	r.CPU1 = benchCPU(stepDur, 1)
	progress("Processeur (tous les cœurs)", .25)
	r.CPUN = benchCPU(stepDur, runtime.NumCPU())
	progress("Mémoire", .5)
	r.RAM = benchRAM(stepDur)
	progress("Disque", .75)
	r.DiskW, r.DiskR = benchDisk(diskDir, diskSize)
	r.Date = time.Now()
	r.Score = benchScore(r)
	progress("Terminé", 1)
	return r
}

type benchStore struct {
	mu   sync.Mutex
	path string
	R    []benchResult
}

var benches = &benchStore{}

func (b *benchStore) load(path string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.path = path
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &b.R)
	}
}

func (b *benchStore) add(r benchResult) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.R = append(b.R, r)
	if len(b.R) > 30 {
		b.R = append(b.R[:1], b.R[len(b.R)-29:]...) // always keep the very first run ("before")
	}
	if b.path != "" {
		data, _ := json.Marshal(b.R)
		os.MkdirAll(filepath.Dir(b.path), 0o755)
		os.WriteFile(b.path, data, 0o644)
	}
}

func (b *benchStore) list() []benchResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]benchResult(nil), b.R...)
}

// ---------- network: DNS and game-region latency ----------

type dnsServer struct {
	Name      string
	Primary   string
	Secondary string
}

var dnsServers = []dnsServer{
	{"Cloudflare", "1.1.1.1", "1.0.0.1"},
	{"Google", "8.8.8.8", "8.8.4.4"},
	{"Quad9", "9.9.9.9", "149.112.112.112"},
	{"OpenDNS", "208.67.222.222", "208.67.220.220"},
}

type dnsResult struct {
	Name, Primary, Secondary string
	Ms                       float64 // median, -1 = unreachable
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return -1
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

var dnsDomains = []string{"google.com", "discord.com", "youtube.com", "epicgames.com", "riotgames.com", "steampowered.com"}

func testDNS(s dnsServer) dnsResult {
	res := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 1500 * time.Millisecond}
		return d.DialContext(ctx, "udp", net.JoinHostPort(s.Primary, "53"))
	}}
	var times []float64
	for _, d := range dnsDomains {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		start := time.Now()
		_, err := res.LookupHost(ctx, d)
		cancel()
		if err == nil {
			times = append(times, float64(time.Since(start).Microseconds())/1000)
		}
	}
	ms := -1.0
	if len(times) >= len(dnsDomains)/2 {
		ms = median(times)
	}
	return dnsResult{s.Name, s.Primary, s.Secondary, ms}
}

// testAllDNS returns servers fastest first (unreachable last).
func testAllDNS() []dnsResult {
	out := make([]dnsResult, len(dnsServers))
	var wg sync.WaitGroup
	for i, s := range dnsServers {
		wg.Add(1)
		go func() { defer wg.Done(); out[i] = testDNS(s) }()
	}
	wg.Wait()
	sortDNS(out)
	return out
}

func sortDNS(r []dnsResult) {
	sort.SliceStable(r, func(i, j int) bool {
		a, b := r[i].Ms, r[j].Ms
		if a < 0 {
			return false
		}
		return b < 0 || a < b
	})
}

type region struct {
	Name, Host string
}

// AWS regions host most EU game servers (Fortnite, Valorant, Riot, Epic…).
var regions = []region{
	{"Paris", "dynamodb.eu-west-3.amazonaws.com"},
	{"Francfort", "dynamodb.eu-central-1.amazonaws.com"},
	{"Londres", "dynamodb.eu-west-2.amazonaws.com"},
	{"Irlande", "dynamodb.eu-west-1.amazonaws.com"},
	{"Stockholm", "dynamodb.eu-north-1.amazonaws.com"},
	{"USA Est", "dynamodb.us-east-1.amazonaws.com"},
}

type regionResult struct {
	Name string
	Ms   float64 // -1 = unreachable
}

// tcpLatency measures the best TCP handshake time (≈ round trip) over n tries.
func tcpLatency(host string, n int) float64 {
	best := -1.0
	addrs, err := net.LookupHost(host)
	if err != nil || len(addrs) == 0 {
		return -1
	}
	for i := 0; i < n; i++ {
		start := time.Now()
		c, err := net.DialTimeout("tcp", net.JoinHostPort(addrs[0], "443"), 2*time.Second)
		if err != nil {
			continue
		}
		ms := float64(time.Since(start).Microseconds()) / 1000
		c.Close()
		if best < 0 || ms < best {
			best = ms
		}
	}
	return best
}

func testRegions() []regionResult {
	out := make([]regionResult, len(regions))
	var wg sync.WaitGroup
	for i, r := range regions {
		wg.Add(1)
		go func() { defer wg.Done(); out[i] = regionResult{r.Name, tcpLatency(r.Host, 3)} }()
	}
	wg.Wait()
	return out
}
