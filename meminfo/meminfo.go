// Package meminfo reads the memory available for new work from /proc/meminfo.
package meminfo

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
)

// Gauge implements port.Gauge on a meminfo file; an empty Path means /proc/meminfo.
type Gauge struct {
	Path string
}

// AvailableKiB returns the MemAvailable line in KiB.
func (g Gauge) AvailableKiB() (int64, error) {
	path := g.Path
	if path == "" {
		path = "/proc/meminfo"
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		rest, ok := strings.CutPrefix(sc.Text(), "MemAvailable:")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			break
		}
		return strconv.ParseInt(fields[0], 10, 64)
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, errors.New("no MemAvailable line")
}
