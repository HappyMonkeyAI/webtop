package collect

type Sample struct {
	T       int64    `json:"t"`
	Host    *Host    `json:"host,omitempty"`
	CPU     *CPU     `json:"cpu,omitempty"`
	Mem     *Mem     `json:"mem,omitempty"`
	Disk    *Disk    `json:"disk,omitempty"`
	Net     *Net     `json:"net,omitempty"`
	GPU     *GPU     `json:"gpu,omitempty"`
	Procs   []Proc   `json:"procs,omitempty"`
	Battery *Battery `json:"battery,omitempty"`
	Sensors *Sensors `json:"sensors,omitempty"`
}

type Host struct {
	Name    string `json:"name"`
	OS      string `json:"os"`
	UptimeS uint64 `json:"uptime_s"`
}

type CPU struct {
	Total   float64   `json:"total"`
	PerCore []float64 `json:"per_core"`
	Cores   int       `json:"cores"`
	MHz     float64   `json:"mhz"`
}

type Mem struct {
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Available uint64  `json:"available"`
	UsedPct   float64 `json:"used_pct"`
	SwapTotal uint64  `json:"swap_total"`
	SwapUsed  uint64  `json:"swap_used"`
	SwapPct   float64 `json:"swap_pct"`
}

type Disk struct {
	Volumes  []Volume `json:"volumes"`
	ReadBps  float64  `json:"read_bps"`
	WriteBps float64  `json:"write_bps"`
}

type Volume struct {
	Mount   string  `json:"mount"`
	Total   uint64  `json:"total"`
	Free    uint64  `json:"free"`
	UsedPct float64 `json:"used_pct"`
}

type Net struct {
	Interfaces []Interface `json:"interfaces"`
}

type Interface struct {
	Name    string  `json:"name"`
	RxBps   float64 `json:"rx_bps"`
	TxBps   float64 `json:"tx_bps"`
	RxTotal uint64  `json:"rx_total"`
	TxTotal uint64  `json:"tx_total"`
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
}

type Proc struct {
	Name string  `json:"name"`
	PID  int32   `json:"pid"`
	CPU  float64 `json:"cpu"`
	RSS  uint64  `json:"rss"`
}

type Battery struct {
	Pct   int    `json:"pct"`
	AC    bool   `json:"ac"`
	State string `json:"state"`
}

type Sensors struct {
	Temps []Sensor `json:"temps"`
	Fans  []Sensor `json:"fans"`
}

type Sensor struct {
	Label string  `json:"label"`
	C     float64 `json:"c,omitempty"`
	RPM   float64 `json:"rpm,omitempty"`
}
