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
