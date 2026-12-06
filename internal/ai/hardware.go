package ai

import (
	"bufio"
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"strom/internal/execx"
)

// Tier ids (§19.8).
const (
	Tier8     = "8gb"
	Tier16    = "16gb"
	Tier32    = "32gb"
	TierIntel = "intel"
)

// Hardware is what tier detection needs to know.
type Hardware struct {
	MemBytes     int64  `json:"memBytes"`
	AppleSilicon bool   `json:"appleSilicon"`
	OS           string `json:"os"`
}

// HardwareProbe reads the hardware facts (behind an interface for tests).
type HardwareProbe interface {
	Probe() Hardware
}

// SystemProbe is the real probe: sysctl on darwin, /proc/meminfo on Linux.
type SystemProbe struct{}

func (SystemProbe) Probe() Hardware {
	h := Hardware{OS: runtime.GOOS}
	if runtime.GOOS == "darwin" {
		h.MemBytes = sysctlInt("hw.memsize")
		h.AppleSilicon = sysctlInt("hw.optional.arm64") == 1
		return h
	}
	h.MemBytes = procMemTotal("/proc/meminfo")
	// Off macOS there is no "Intel Mac" penalty: arm64 or amd64 Linux gets
	// the RAM tier.
	h.AppleSilicon = true
	return h
}

func sysctlInt(name string) int64 {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := execx.Output(ctx, execx.Spec{Name: "/usr/sbin/sysctl", Args: []string{"-n", name}, Timeout: -1})
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return n
}

func procMemTotal(path string) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, _ := strconv.ParseInt(fields[1], 10, 64)
			return kb * 1024
		}
	}
	return 0
}

// StaticProbe returns fixed facts (tests).
type StaticProbe Hardware

func (s StaticProbe) Probe() Hardware { return Hardware(s) }

const gib = int64(1) << 30

// TierFor maps hardware to a tier: Intel Macs → intel; ≥ 32 GB → 32gb;
// ≥ 16 GB → 16gb; else 8gb. Thresholds allow for RAM reported slightly
// below the nominal size (e.g. 15.9 GiB in VMs).
func TierFor(h Hardware) string {
	if h.OS == "darwin" && !h.AppleSilicon {
		return TierIntel
	}
	switch {
	case h.MemBytes >= 31*gib:
		return Tier32
	case h.MemBytes >= 15*gib:
		return Tier16
	default:
		return Tier8
	}
}

// TierModels are the default model names of a tier.
type TierModels struct {
	Fast  string `json:"fast"`
	Smart string `json:"smart"`
	Embed string `json:"embed"`
	// GardenOnDemand: the gardener does not run on a schedule (8 GB).
	GardenOnDemand bool `json:"gardenOnDemand"`
	// PowerOnly: indexing only on power (Intel).
	PowerOnly bool `json:"powerOnly"`
}

// DefaultTierModels are §19.8's defaults (overridable via settings.models).
var DefaultTierModels = map[string]TierModels{
	Tier8:     {Fast: "qwen3.5:4b", Smart: "qwen3.5:4b", Embed: "embeddinggemma", GardenOnDemand: true},
	Tier16:    {Fast: "qwen3.5:4b", Smart: "gemma4:12b", Embed: "qwen3-embedding:0.6b"},
	Tier32:    {Fast: "qwen3.5:4b", Smart: "qwen3.8:27b", Embed: "qwen3-embedding:0.6b"},
	TierIntel: {Fast: "qwen3.5:4b", Smart: "qwen3.5:4b", Embed: "embeddinggemma", GardenOnDemand: true, PowerOnly: true},
}

// ApproxModelBytes are rough download sizes shown before a pull (Ollama
// reports exact sizes only after installation).
var ApproxModelBytes = map[string]int64{
	"qwen3.5:4b":           3_400_000_000,
	"gemma4:12b":           8_100_000_000,
	"qwen3.8:27b":          17_000_000_000,
	"embeddinggemma":       622_000_000,
	"qwen3-embedding:0.6b": 639_000_000,
}
