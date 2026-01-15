package reporting

import (
	"fmt"
	"time"
)

type Period struct {
	Start    time.Time
	End      time.Time
	Timezone string
}

func (p Period) Validate() (*time.Location, error) {
	loc, err := p.location()
	if err != nil {
		return nil, err
	}

	start := p.Start.In(loc)
	end := p.End.In(loc)
	if start.After(end) {
		return nil, fmt.Errorf("reporting: period start is after end")
	}

	return loc, nil
}

func (p Period) BoundsUTC() (time.Time, time.Time, *time.Location, error) {
	loc, err := p.Validate()
	if err != nil {
		return time.Time{}, time.Time{}, nil, err
	}

	start := p.Start.In(loc).UTC()
	end := p.End.In(loc).UTC()
	return start, end, loc, nil
}

func (p Period) location() (*time.Location, error) {
	if p.Timezone == "" || p.Timezone == "UTC" {
		return time.UTC, nil
	}

	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return nil, fmt.Errorf("reporting: invalid timezone %q: %w", p.Timezone, err)
	}
	return loc, nil
}
