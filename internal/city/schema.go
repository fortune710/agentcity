package city

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

var forbiddenTopLevel = []string{"height", "testStatus", "weather", "test", "tier"}

// ParseCityJSON unmarshals city.json and rejects unknown/forbidden fields.
func ParseCityJSON(data []byte) (*City, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var c City
	if err := dec.Decode(&c); err != nil {
		msg := err.Error()
		for _, f := range forbiddenTopLevel {
			if strings.Contains(msg, `"`+f+`"`) || strings.Contains(msg, f) {
				return nil, fmt.Errorf("forbidden field %q in city.json: %w", f, err)
			}
		}
		return nil, fmt.Errorf("parse city.json: %w", err)
	}
	if err := Validate(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Validate checks required fields and invariants.
func Validate(c *City) error {
	if c == nil {
		return fmt.Errorf("city is nil")
	}
	if c.Version != 1 {
		return fmt.Errorf("unsupported city version %d", c.Version)
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("city name is required")
	}
	if c.Grid.Unit <= 0 {
		return fmt.Errorf("grid.unit must be > 0")
	}
	if c.Grid.RoadWidth < 1 {
		return fmt.Errorf("grid.roadWidth must be >= 1")
	}
	if c.CityID != "" && !strings.HasPrefix(c.CityID, "cty_") {
		return fmt.Errorf("cityId must start with cty_")
	}
	for _, d := range c.Districts {
		if !strings.HasPrefix(d.ID, "dst_") {
			return fmt.Errorf("district id %q must start with dst_", d.ID)
		}
	}
	for _, b := range c.Buildings {
		if !strings.HasPrefix(b.ID, "b_") {
			return fmt.Errorf("building id %q must start with b_", b.ID)
		}
		if b.LotStatus != "occupied" && b.LotStatus != "empty" {
			return fmt.Errorf("building %s has invalid lotStatus %q", b.ID, b.LotStatus)
		}
		if b.Footprint.W < 1 || b.Footprint.W > 6 || b.Footprint.D < 1 || b.Footprint.D > 6 {
			return fmt.Errorf("building %s footprint out of range 1..6", b.ID)
		}
	}
	return nil
}
