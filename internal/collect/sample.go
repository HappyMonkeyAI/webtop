package collect

type Sample struct {
	T      int64   `json:"t"`
	Host   *Host   `json:"host,omitempty"`
	System *System `json:"system,omitempty"`
	CPU    *CPU    `json:"cpu,omitempty"`
	Mem    *Mem    `json:"mem,omitempty"`
	Disk   *Disk   `json:"disk,omitempty"`
	Net    *Net    `json:"net,omitempty"`
	GPU    *GPU    `json:"gpu,omitempty"`
	// GPUs lists every NVIDIA GPU when there is more than one; GPU is
	// always the first (lowest index) for older viewers.
	GPUs    []GPU     `json:"gpus,omitempty"`
	Procs   *ProcList `json:"procs,omitempty"`
	Battery *Battery  `json:"battery,omitempty"`
	Sensors *Sensors  `json:"sensors,omitempty"`
}

type Host struct {
	Name    string `json:"name"`
	OS      string `json:"os"`
	UptimeS uint64 `json:"uptime_s"`
	// TimeMS is the host's wall clock (Unix ms) when the sample was taken.
	// TZOffsetS and TZ describe the host's local zone at that instant, so the
	// viewer can show host time even when its own clock or zone differ.
	TimeMS    int64  `json:"time_ms"`
	TZOffsetS int    `json:"tz_offset_s"`
	TZ        string `json:"tz,omitempty"`
}

// System is mostly static inventory, read once per collector start (process
// count is refreshed periodically). The same pointer is reused between ticks.
type System struct {
	OS            string  `json:"os"`
	Platform      string  `json:"platform,omitempty"`
	Kernel        string  `json:"kernel,omitempty"`
	Arch          string  `json:"arch"`
	CPUModel      string  `json:"cpu_model,omitempty"`
	CPUVendor     string  `json:"cpu_vendor,omitempty"`
	PhysicalCores int     `json:"physical_cores,omitempty"`
	LogicalCores  int     `json:"logical_cores"`
	BaseMHz       float64 `json:"base_mhz,omitempty"`
	CacheKB       int32   `json:"cache_kb,omitempty"`
	MemTotal      uint64  `json:"mem_total,omitempty"`
	BootTime      int64   `json:"boot_time,omitempty"`
	Procs         uint64  `json:"procs,omitempty"`
	Virtual       string  `json:"virtualization,omitempty"`
}

type CPU struct {
	Total   float64   `json:"total"`
	PerCore []float64 `json:"per_core"`
	Cores   int       `json:"cores"`
	MHz     float64   `json:"mhz"`
	Model   string    `json:"model,omitempty"`
	// User, System, IRQ are shares of total CPU time since the last tick.
	User   float64 `json:"user"`
	System float64 `json:"system"`
	IRQ    float64 `json:"irq,omitempty"`
	// System-wide counts (Windows only).
	Processes int `json:"processes,omitempty"`
	Threads   int `json:"threads,omitempty"`
	Handles   int `json:"handles,omitempty"`
}

type Mem struct {
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Available uint64  `json:"available"`
	UsedPct   float64 `json:"used_pct"`
	SwapTotal uint64  `json:"swap_total"`
	SwapUsed  uint64  `json:"swap_used"`
	SwapPct   float64 `json:"swap_pct"`
	// Optional platform detail. Commit is Windows' commit charge; Cached and
	// Buffers are Linux page cache figures.
	CommitTotal uint64 `json:"commit_total,omitempty"`
	CommitLimit uint64 `json:"commit_limit,omitempty"`
	Cached      uint64 `json:"cached,omitempty"`
	Buffers     uint64 `json:"buffers,omitempty"`
	// Windows memory composition from GetPerformanceInfo.
	CommitPeak     uint64 `json:"commit_peak,omitempty"`
	SystemCache    uint64 `json:"system_cache,omitempty"`
	KernelPaged    uint64 `json:"kernel_paged,omitempty"`
	KernelNonpaged uint64 `json:"kernel_nonpaged,omitempty"`
}

type Disk struct {
	Volumes  []Volume `json:"volumes"`
	ReadBps  float64  `json:"read_bps"`
	WriteBps float64  `json:"write_bps"`
	// Cumulative bytes since boot, summed over all devices.
	ReadTotal  uint64 `json:"read_total"`
	WriteTotal uint64 `json:"write_total"`
	// Operations per second and average service time (ms per operation)
	// across all devices since the previous tick.
	ReadIOPS   float64 `json:"read_iops"`
	WriteIOPS  float64 `json:"write_iops"`
	ReadLatMS  float64 `json:"read_lat_ms"`
	WriteLatMS float64 `json:"write_lat_ms"`
}

type Volume struct {
	Mount   string  `json:"mount"`
	Total   uint64  `json:"total"`
	Free    uint64  `json:"free"`
	Used    uint64  `json:"used"`
	UsedPct float64 `json:"used_pct"`
	FSType  string  `json:"fstype,omitempty"`
	// Per-volume I/O, when the OS reports counters keyed by the same name
	// (drive letters on Windows, device names on Linux).
	ReadBps    float64 `json:"read_bps"`
	WriteBps   float64 `json:"write_bps"`
	BusyPct    float64 `json:"busy_pct"`
	HasIO      bool    `json:"has_io,omitempty"`
	ReadIOPS   float64 `json:"read_iops"`
	WriteIOPS  float64 `json:"write_iops"`
	ReadLatMS  float64 `json:"read_lat_ms"`
	WriteLatMS float64 `json:"write_lat_ms"`
}

type Net struct {
	Interfaces []Interface `json:"interfaces"`
}

type Interface struct {
	Name    string   `json:"name"`
	RxBps   float64  `json:"rx_bps"`
	TxBps   float64  `json:"tx_bps"`
	RxTotal uint64   `json:"rx_total"`
	TxTotal uint64   `json:"tx_total"`
	RxPps   float64  `json:"rx_pps"`
	TxPps   float64  `json:"tx_pps"`
	Errors  uint64   `json:"errors,omitempty"`
	Drops   uint64   `json:"drops,omitempty"`
	MTU     int      `json:"mtu,omitempty"`
	Addrs   []string `json:"addrs,omitempty"`
}

type GPU struct {
	Name        string  `json:"name"`
	Util        float64 `json:"util"`
	VRAMUsedMB  uint64  `json:"vram_used_mb"`
	VRAMTotalMB uint64  `json:"vram_total_mb"`
	TempC       float64 `json:"temp_c"`
	PowerW      float64 `json:"power_w"`
	FanPct      float64 `json:"fan_pct"`
	CoreMHz     float64 `json:"core_mhz"`
	MemMHz      float64 `json:"mem_mhz"`
	// Extended nvidia-smi fields; zero or empty when the driver lacks them.
	Driver      string  `json:"driver,omitempty"`
	PState      string  `json:"pstate,omitempty"`
	PowerLimitW float64 `json:"power_limit_w,omitempty"`
	MemUtil     float64 `json:"mem_util"`
	EncUtil     float64 `json:"enc_util"`
	DecUtil     float64 `json:"dec_util"`
	PCIeGen     int     `json:"pcie_gen,omitempty"`
	PCIeWidth   int     `json:"pcie_width,omitempty"`
	MaxCoreMHz  float64 `json:"max_core_mhz,omitempty"`
	MaxMemMHz   float64 `json:"max_mem_mhz,omitempty"`
	Index       int     `json:"index"`
	// Via names the source when it is not nvidia-smi ("amdgpu"), so the
	// viewer knows why the NVIDIA-only fields are absent.
	Via string `json:"via,omitempty"`
	// Throttle names the active clock limits (power cap, thermal, ...).
	// null means the driver does not report them; [] means none active.
	Throttle []string `json:"throttle"`
}

// ProcList is one process scan ranked four ways. Apps group processes
// that share a name; their CPU and RSS are sums and Count is how many.
type ProcList struct {
	ByCPU   []Proc `json:"by_cpu"`
	ByMem   []Proc `json:"by_mem"`
	AppsCPU []Proc `json:"apps_cpu"`
	AppsMem []Proc `json:"apps_mem"`
	Total   int    `json:"total"`
}

// Proc is a process or, in the app lists, a group of them. CPU is percent
// of one logical core (so it can exceed 100 for multi-threaded work).
type Proc struct {
	Name  string  `json:"name"`
	PID   int32   `json:"pid,omitempty"`
	CPU   float64 `json:"cpu"`
	RSS   uint64  `json:"rss"`
	Count int     `json:"count,omitempty"`
}

type Battery struct {
	Pct   int    `json:"pct"`
	AC    bool   `json:"ac"`
	State string `json:"state"`
	// RemainingS is the OS estimate of time left on battery; 0 when unknown.
	RemainingS int `json:"remaining_s,omitempty"`
}

type Sensors struct {
	Temps []Sensor `json:"temps"`
	Fans  []Sensor `json:"fans"`
	// Hardware holds every reading LibreHardwareMonitor exposes, grouped by
	// the device that reports it (CPU, GPU, board chip, drive, ...).
	Hardware []SensorDevice `json:"hardware,omitempty"`
}

type SensorDevice struct {
	Name string `json:"name"`
	// Type is the LHM hardware class from the SensorId (amdcpu, gpu-nvidia,
	// nvme, battery, ...), so viewers can find a device without guessing
	// from its display name.
	Type     string    `json:"type,omitempty"`
	Readings []Reading `json:"readings"`
}

// Reading is one LHM sensor. Kind is the SensorId type segment (temperature,
// fan, voltage, clock, load, power, data, throughput, control, ...).
type Reading struct {
	Label string  `json:"label"`
	Kind  string  `json:"kind"`
	Value float64 `json:"v"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Unit  string  `json:"unit,omitempty"`
}

type Sensor struct {
	Label string  `json:"label"`
	C     float64 `json:"c,omitempty"`
	RPM   float64 `json:"rpm,omitempty"`
}
