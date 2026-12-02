package collect

import "testing"

const lhmFixture = `{
  "Text": "Sensor",
  "Children": [
    {
      "Text": "Computer",
      "Children": [
        {
          "Text": "ASUS Board",
          "Children": [
            {
              "Text": "Temperatures",
              "Children": [
                {"Text": "GPU Core", "Value": "61.5 °C", "SensorId": "/gpu-nvidia/0/temperature/0"},
                {"Text": "CPU Package", "Value": "45.0 °C", "SensorId": "/intelcpu/0/temperature/4"}
              ]
            },
            {
              "Text": "Fans",
              "Children": [
                {"Text": "CPU Fan", "Value": "1,200 RPM", "SensorId": "/lpc/nct6798d/fan/0"}
              ]
            }
          ]
        }
      ]
    }
  ]
}`

func TestParseLHM(t *testing.T) {
	s := ParseLHM([]byte(lhmFixture))
	if s == nil {
		t.Fatal("nil sensors")
	}
	if len(s.Temps) != 2 {
		t.Fatalf("temps = %d, want 2", len(s.Temps))
	}
	if s.Temps[0].Label != "CPU Package" || s.Temps[0].C != 45 {
		t.Errorf("CPU package not prioritised: %+v", s.Temps[0])
	}
	if s.Temps[1].Label != "GPU Core" || s.Temps[1].C != 61.5 {
		t.Errorf("GPU temp wrong: %+v", s.Temps[1])
	}
	if len(s.Fans) != 1 || s.Fans[0].RPM != 1200 {
		t.Errorf("fan parse wrong: %+v", s.Fans)
	}
}

func TestParseLHMInvalid(t *testing.T) {
	if s := ParseLHM([]byte("not json")); s != nil {
		t.Fatalf("expected nil, got %+v", s)
	}
}

const lhmFullFixture = `{
  "Text": "Sensor",
  "Children": [{
    "Text": "DESKTOP",
    "Children": [
      {
        "Text": "AMD Ryzen 9 7950X",
        "Children": [
          {"Text": "Voltages", "Children": [
            {"Text": "Core (SVI2 TFN)", "Value": "1.125 V", "Min": "0.900 V", "Max": "1.400 V", "SensorId": "/amdcpu/0/voltage/0"}
          ]},
          {"Text": "Clocks", "Children": [
            {"Text": "Core #1", "Value": "5,450.0 MHz", "SensorId": "/amdcpu/0/clock/1"}
          ]},
          {"Text": "Temperatures", "Children": [
            {"Text": "Core (Tctl/Tdie)", "Value": "71.3 °C", "SensorId": "/amdcpu/0/temperature/2"}
          ]}
        ]
      },
      {
        "Text": "ASUS Board",
        "Children": [{
          "Text": "Nuvoton NCT6799D",
          "Children": [
            {"Text": "Fans", "Children": [
              {"Text": "Fan #2", "Value": "980 RPM", "SensorId": "/lpc/nct6799d/0/fan/1"}
            ]}
          ]
        }]
      }
    ]
  }]
}`

func TestParseLHMHardware(t *testing.T) {
	s := ParseLHM([]byte(lhmFullFixture))
	if s == nil {
		t.Fatal("nil sensors")
	}
	if len(s.Hardware) != 2 {
		t.Fatalf("hardware = %d, want 2: %+v", len(s.Hardware), s.Hardware)
	}
	cpu := s.Hardware[0]
	if cpu.Name != "AMD Ryzen 9 7950X" || cpu.Type != "amdcpu" || len(cpu.Readings) != 3 {
		t.Fatalf("cpu device wrong: %+v", cpu)
	}
	v := cpu.Readings[0]
	if v.Kind != "voltage" || v.Value != 1.125 || v.Min != 0.9 || v.Max != 1.4 || v.Unit != "V" {
		t.Errorf("voltage reading wrong: %+v", v)
	}
	if c := cpu.Readings[1]; c.Kind != "clock" || c.Value != 5450 || c.Unit != "MHz" {
		t.Errorf("clock reading wrong: %+v", c)
	}
	// Nested chips are named after the chip, not the board.
	if chip := s.Hardware[1]; chip.Name != "Nuvoton NCT6799D" || chip.Type != "lpc" || chip.Readings[0].Kind != "fan" {
		t.Errorf("chip device wrong: %+v", chip)
	}
	if len(s.Temps) != 1 || len(s.Fans) != 1 {
		t.Errorf("summary lists wrong: temps=%v fans=%v", s.Temps, s.Fans)
	}
}
