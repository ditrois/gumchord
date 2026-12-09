package tuner

import (
	"app/resources"
	"encoding/json/v2"
	"math"
)

type Instrument struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Strings     []String `json:"strings"`
}

type String struct {
	Number int    `json:"number"`
	Note   string `json:"note"`
	MIDI   int    `json:"midi"`
}

func (s String) Frequency() float64 { return 440 * math.Pow(2, float64(s.MIDI-69)/12) }

func Presets() ([]Instrument, error) {
	var instruments []Instrument
	err := json.Unmarshal(resources.TuningsJSON, &instruments)
	return instruments, err
}
