package daemon

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// loadAverage is the machine's 1-minute load average, or false when the platform does not say. One read costs a
// process on macOS, so loadCache keeps the answer for a while.
func loadAverage() (float64, bool) {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			v, err := strconv.ParseFloat(f[0], 64)
			return v, err == nil
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil { // "{ 1.23 1.50 1.60 }"
			if f := strings.Fields(strings.Trim(strings.TrimSpace(string(out)), "{}")); len(f) > 0 {
				v, err := strconv.ParseFloat(f[0], 64)
				return v, err == nil
			}
		}
	}
	return 0, false
}

// loadCache remembers the load average for loadTTL.
type loadCache struct {
	mu   sync.Mutex
	at   time.Time
	load float64
	ok   bool
}

const loadTTL = 10 * time.Second

func (c *loadCache) get(now time.Time) (float64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() || now.Sub(c.at) >= loadTTL {
		c.load, c.ok = loadAverage()
		c.at = now
	}
	return c.load, c.ok
}
