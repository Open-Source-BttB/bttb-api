package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const WeatherToolName string = "get_weather"
const WeatherToolDescription string = "Get the weather for a given location"

const WeatherJSONSchema string = `{
	"title": "` + WeatherToolName + `",
	"description": "` + WeatherToolDescription + `",
	"type": "object",
	"properties": {
	  "location": {
		"type": "string",
		"description": "Location to get weather for"
	  },
	  "unit": {
		"type": "string",
		"description": "Unit to get weather in",
		"enum": ["celsius", "fahrenheit"]
	  }
	},
	"required": ["location", "unit"],
	"additionalProperties": false
}`

type weatherParams struct {
	Location string `json:"location"`
	Unit     string `json:"unit"`
}

// Weather fetches current hourly temperature for a location using OpenStreetMap + Open-Meteo
func Weather(ctx context.Context, args *weatherParams) (interface{}, error) {
	if args == nil {
		return nil, errors.New("missing arguments")
	}
	location := strings.TrimSpace(args.Location)
	if location == "" {
		return nil, errors.New("location is required")
	}
	unit := strings.ToLower(strings.TrimSpace(args.Unit))
	if unit == "" {
		unit = "celsius"
	}
	if unit != "celsius" && unit != "fahrenheit" {
		return nil, fmt.Errorf("invalid unit: %s", unit)
	}

	client := &http.Client{Timeout: 15 * time.Second}

	// 1) Geocode location via Nominatim
	geoURL := "https://nominatim.openstreetmap.org/search?q=" + url.QueryEscape(location) + "&format=json&limit=1"
	geoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, geoURL, nil)
	if err != nil {
		return nil, err
	}
	geoReq.Header.Set("User-Agent", "bttb-ai-weather-tool/1.0")

	geoRes, err := client.Do(geoReq)
	if err != nil {
		return nil, fmt.Errorf("geocoding request failed: %w", err)
	}
	defer geoRes.Body.Close()
	if geoRes.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("geocoding failed: status %d", geoRes.StatusCode)
	}

	var geoData []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(geoRes.Body).Decode(&geoData); err != nil {
		return nil, fmt.Errorf("failed to decode geocoding response: %w", err)
	}
	if len(geoData) == 0 {
		return nil, errors.New("invalid location")
	}

	lat := geoData[0].Lat
	lon := geoData[0].Lon

	// 2) Fetch weather via Open-Meteo
	weatherURL := "https://api.open-meteo.com/v1/forecast?latitude=" + url.QueryEscape(lat) + "&longitude=" + url.QueryEscape(lon) + "&hourly=temperature_2m&temperature_unit=" + url.QueryEscape(unit)
	wxReq, err := http.NewRequestWithContext(ctx, http.MethodGet, weatherURL, nil)
	if err != nil {
		return nil, err
	}
	wxRes, err := client.Do(wxReq)
	if err != nil {
		return nil, fmt.Errorf("weather request failed: %w", err)
	}
	defer wxRes.Body.Close()
	if wxRes.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather fetch failed: status %d", wxRes.StatusCode)
	}

	var weather struct {
		Hourly struct {
			Time          []string  `json:"time"`
			Temperature2m []float64 `json:"temperature_2m"`
		} `json:"hourly"`
	}
	if err := json.NewDecoder(wxRes.Body).Decode(&weather); err != nil {
		return nil, fmt.Errorf("failed to decode weather response: %w", err)
	}

	// 3) Current hour in UTC ISO truncated to hour
	now := time.Now().UTC()
	currentHourISO := now.Format("2006-01-02T15:00")

	// 4) Find matching index
	idx := -1
	for i, t := range weather.Hourly.Time {
		if strings.HasPrefix(t, currentHourISO) { // times may include seconds
			idx = i
			break
		}
	}
	if idx < 0 || idx >= len(weather.Hourly.Temperature2m) {
		return nil, errors.New("temperature data unavailable")
	}

	return map[string]interface{}{
		"location":    location,
		"temperature": weather.Hourly.Temperature2m[idx],
		"unit":        unit,
	}, nil
}
