package main

import (
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	metricsInterval = 2 * time.Second
	metricsCapacity = 150 // 5 minutes at 2s interval
)

type metricsPoint struct {
	Time       int64   `json:"t"`
	CPUPct     float64 `json:"cpu_pct"`
	Load1      float64 `json:"load1"`
	Load5      float64 `json:"load5"`
	Load15     float64 `json:"load15"`
	TempC      float64 `json:"temp_c"`
	TempSource string  `json:"temp_source,omitempty"`
	DDRTempC   float64 `json:"ddr_temp_c,omitempty"`
	MemPct     float64 `json:"mem_pct"`
	MemUsedMB  int64   `json:"mem_used_mb"`
	MemTotalMB int64   `json:"mem_total_mb"`
	MemAvailMB int64   `json:"mem_avail_mb"`
}

type cpuTimes struct {
	Total uint64
	Idle  uint64
}

type metricsStoreType struct {
	mu       sync.RWMutex
	points   []metricsPoint
	lastCPU  cpuTimes
	primed   bool
	interval time.Duration
}

var metricsStore = &metricsStoreType{interval: metricsInterval}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func readCPUTimes() (cpuTimes, bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}, false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != "cpu" {
			continue
		}
		var vals []uint64
		for _, s := range f[1:] {
			v, err := strconv.ParseUint(s, 10, 64)
			if err != nil {
				return cpuTimes{}, false
			}
			vals = append(vals, v)
		}
		// user nice system idle iowait irq softirq steal
		n := len(vals)
		if n > 8 {
			n = 8
		}
		var total uint64
		for i := 0; i < n; i++ {
			total += vals[i]
		}
		idle := vals[3]
		if n > 4 {
			idle += vals[4]
		}
		return cpuTimes{Total: total, Idle: idle}, true
	}
	return cpuTimes{}, false
}

func readLoadAvg() (float64, float64, float64) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0, 0, 0
	}
	a, _ := strconv.ParseFloat(f[0], 64)
	c, _ := strconv.ParseFloat(f[1], 64)
	d, _ := strconv.ParseFloat(f[2], 64)
	return a, c, d
}

func readThermalZones() (cpuTemp float64, cpuSource string, ddrTemp float64) {
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, zone := range zones {
		typeRaw, err := os.ReadFile(filepath.Join(zone, "type"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(typeRaw))
		low := strings.ToLower(name)
		tempRaw, err := os.ReadFile(filepath.Join(zone, "temp"))
		if err != nil {
			continue
		}
		raw, err := strconv.ParseFloat(strings.TrimSpace(string(tempRaw)), 64)
		if err != nil {
			continue
		}
		temp := raw
		if raw > 1000 {
			temp = raw / 1000
		}
		if temp <= 0 || temp > 150 {
			continue
		}
		isDDR := strings.Contains(low, "ddr") || strings.Contains(low, "mem")
		isCPU := strings.Contains(low, "soc") || strings.Contains(low, "cpu") || strings.Contains(low, "cluster") || strings.Contains(low, "tsens") || strings.Contains(low, "ap")
		if isDDR {
			if ddrTemp == 0 {
				ddrTemp = temp
			}
			continue
		}
		if isCPU && cpuTemp == 0 {
			cpuTemp = temp
			cpuSource = name
			continue
		}
		if cpuTemp == 0 {
			cpuTemp = temp
			cpuSource = name
		}
	}
	return cpuTemp, cpuSource, ddrTemp
}

func (m *metricsStoreType) sample() {
	now := time.Now()
	ct, ok := readCPUTimes()
	cpuPct := 0.0
	if m.primed && ok {
		if ct.Total > m.lastCPU.Total && ct.Idle >= m.lastCPU.Idle && ct.Total-ct.Idle >= m.lastCPU.Total-m.lastCPU.Idle {
			dt := ct.Total - m.lastCPU.Total
			di := ct.Idle - m.lastCPU.Idle
			if dt > 0 {
				busy := dt - di
				cpuPct = 100 * float64(busy) / float64(dt)
				if cpuPct < 0 {
					cpuPct = 0
				}
				if cpuPct > 100 {
					cpuPct = 100
				}
			}
		}
	}
	if ok {
		m.lastCPU = ct
		m.primed = true
	}

	load1, load5, load15 := readLoadAvg()
	tempC, tempSource, ddrTemp := readThermalZones()
	mem := readMem()
	memPct := 0.0
	var usedKB, availKB int64
	if mem.Total > 0 {
		availKB = mem.Available
		usedKB = mem.Total - mem.Available
		if usedKB < 0 {
			usedKB = 0
		}
		memPct = 100 * float64(usedKB) / float64(mem.Total)
	}

	pt := metricsPoint{
		Time:       now.UnixMilli(),
		CPUPct:     round1(cpuPct),
		Load1:      round1(load1),
		Load5:      round1(load5),
		Load15:     round1(load15),
		TempC:      round1(tempC),
		TempSource: tempSource,
		DDRTempC:   round1(ddrTemp),
		MemPct:     round1(memPct),
		MemUsedMB:  usedKB / 1024,
		MemTotalMB: mem.Total / 1024,
		MemAvailMB: availKB / 1024,
	}

	m.mu.Lock()
	if len(m.points) >= metricsCapacity {
		copy(m.points, m.points[1:])
		m.points[len(m.points)-1] = pt
	} else {
		m.points = append(m.points, pt)
	}
	m.mu.Unlock()
}

func startMetricsCollector() {
	if ct, ok := readCPUTimes(); ok {
		metricsStore.lastCPU = ct
		metricsStore.primed = true
	}
	go func() {
		// Let the CPU counters advance briefly before the first real sample.
		time.Sleep(300 * time.Millisecond)
		metricsStore.sample()
		ticker := time.NewTicker(metricsInterval)
		defer ticker.Stop()
		for range ticker.C {
			metricsStore.sample()
		}
	}()
}

func apiMetrics(w http.ResponseWriter, r *http.Request) {
	metricsStore.mu.RLock()
	points := append([]metricsPoint(nil), metricsStore.points...)
	interval := metricsStore.interval
	metricsStore.mu.RUnlock()
	var current metricsPoint
	if len(points) > 0 {
		current = points[len(points)-1]
	}
	jsonOK(w, map[string]interface{}{
		"interval_ms": interval.Milliseconds(),
		"capacity":    metricsCapacity,
		"current":     current,
		"history":     points,
	})
}
