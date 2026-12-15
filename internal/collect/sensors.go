package collect

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SensorCollector scrapes LibreHardwareMonitor's local web endpoint. It backs
// off when LHM is not running so the rest of the panel is unaffected.
type SensorCollector struct {
	url     string
	client  *http.Client
	nextTry time.Time
	backoff time.Duration
}

func NewSensors(url string) *SensorCollector {
	if url == "" {
		url = "http://127.0.0.1:8085/data.json"
	}
	return &SensorCollector{
		url:    url,
		client: &http.Client{Timeout: 3 * time.Second},
	}
}

func (s *SensorCollector) Sample() *Sensors {
	// Linux reads hwmon directly; elsewhere the optional LHM scrape below is
	// the only source.
	if out, ok := nativeSensors(); ok {
		return out
	}
	now := time.Now()
	if now.Before(s.nextTry) {
		return nil
	}
	resp, err := s.client.Get(s.url)
	if err != nil {
		s.fail(now)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		s.fail(now)
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		s.fail(now)
		return nil
	}
	out := ParseLHM(body)
	if out == nil {
		s.fail(now)
		return nil
	}
	s.backoff = 0
	s.nextTry = time.Time{}
	return out
}

func (s *SensorCollector) fail(now time.Time) {
	if s.backoff == 0 {
		s.backoff = 5 * time.Second
	} else {
		s.backoff *= 2
		if s.backoff > 60*time.Second {
			s.backoff = 60 * time.Second
		}
	}
	s.nextTry = now.Add(s.backoff)
}

type lhmNode struct {
	Text     string    `json:"Text"`
	Value    string    `json:"Value"`
	Min      string    `json:"Min"`
	Max      string    `json:"Max"`
	SensorID string    `json:"SensorId"`
	Children []lhmNode `json:"Children"`
}

// maxReadings caps how many LHM sensors are forwarded per sample, so a
// server board with hundreds of channels cannot bloat every SSE tick.
const maxReadings = 400

func ParseLHM(body []byte) *Sensors {
	var root lhmNode
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var temps, fans []Sensor
	var devices []SensorDevice
	index := map[string]int{}
	count := 0

	// LHM nests sensors as hardware > type group ("Temperatures") > sensor,
	// so the hardware a sensor belongs to is its grandparent.
	var walk func(n lhmNode, parents []string)
	walk = func(n lhmNode, parents []string) {
		if n.SensorID != "" && n.Value != "" {
			v := parseSensorValue(n.Value)
			label := strings.TrimSpace(n.Text)
			if label == "" {
				label = n.SensorID
			}
			kind := sensorKind(n.SensorID)
			switch kind {
			case "temperature":
				if v > -100 && v < 200 {
					temps = append(temps, Sensor{Label: label, C: round1(v)})
				}
			case "fan":
				if v >= 0 {
					fans = append(fans, Sensor{Label: label, RPM: round0(v)})
				}
			}
			if count < maxReadings {
				hw := "Other"
				if len(parents) >= 2 {
					hw = parents[len(parents)-2]
				}
				i, ok := index[hw]
				if !ok {
					i = len(devices)
					index[hw] = i
					devices = append(devices, SensorDevice{Name: hw, Type: sensorHardware(n.SensorID)})
				}
				devices[i].Readings = append(devices[i].Readings, Reading{
					Label: label,
					Kind:  kind,
					Value: round3(v),
					Min:   round3(parseSensorValue(n.Min)),
					Max:   round3(parseSensorValue(n.Max)),
					Unit:  sensorUnit(n.Value),
				})
				count++
			}
		}
		if len(n.Children) > 0 {
			next := append(parents[:len(parents):len(parents)], strings.TrimSpace(n.Text))
			for _, ch := range n.Children {
				walk(ch, next)
			}
		}
	}
	walk(root, nil)

	sort.SliceStable(temps, func(i, j int) bool {
		return tempScore(temps[i].Label) < tempScore(temps[j].Label)
	})
	if len(temps) > 16 {
		temps = temps[:16]
	}
	if len(fans) > 8 {
		fans = fans[:8]
	}
	return &Sensors{Temps: temps, Fans: fans, Hardware: devices}
}

// sensorKind returns the type segment of an LHM SensorId such as
// "/amdcpu/0/temperature/2" (the second-to-last path element).
func sensorKind(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	if len(parts) < 2 {
		return "other"
	}
	return strings.ToLower(parts[len(parts)-2])
}

// sensorHardware returns the first segment of an LHM SensorId, which names
// the hardware class: amdcpu, intelcpu, gpu-nvidia, gpu-amd, gpu-intel,
// nvme, hdd, lpc, memory, battery, psu, ...
func sensorHardware(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	return strings.ToLower(parts[0])
}

// sensorUnit is whatever follows the number in an LHM value ("1.25 V" -> "V").
func sensorUnit(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) < 2 {
		return ""
	}
	return strings.Join(fields[1:], " ")
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func tempScore(label string) int {
	l := strings.ToLower(label)
	switch {
	case strings.Contains(l, "package"), strings.Contains(l, "tctl"):
		return 0
	case strings.Contains(l, "cpu"):
		return 1
	case strings.Contains(l, "gpu"):
		return 2
	default:
		return 3
	}
}

func parseSensorValue(s string) float64 {
	s = strings.ReplaceAll(s, ",", "")
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return v
}
