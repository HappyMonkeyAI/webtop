package collect

import (
	"encoding/json"
	"io"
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
	SensorID string    `json:"SensorId"`
	Children []lhmNode `json:"Children"`
}

func ParseLHM(body []byte) *Sensors {
	var root lhmNode
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var temps, fans []Sensor
	var walk func(n lhmNode)
	walk = func(n lhmNode) {
		if n.SensorID != "" && n.Value != "" {
			v := parseSensorValue(n.Value)
			label := strings.TrimSpace(n.Text)
			if label == "" {
				label = n.SensorID
			}
			switch {
			case strings.Contains(n.SensorID, "/temperature/"):
				if v > -100 && v < 200 {
					temps = append(temps, Sensor{Label: label, C: round1(v)})
				}
			case strings.Contains(n.SensorID, "/fan/"):
				if v >= 0 {
					fans = append(fans, Sensor{Label: label, RPM: round0(v)})
				}
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)

	sort.SliceStable(temps, func(i, j int) bool {
		return tempScore(temps[i].Label) < tempScore(temps[j].Label)
	})
	if len(temps) > 16 {
		temps = temps[:16]
	}
	if len(fans) > 8 {
		fans = fans[:8]
	}
	return &Sensors{Temps: temps, Fans: fans}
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
