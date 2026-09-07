package age

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var timeUnits = []string{"s", "m", "h", "d", "w", "M", "mo", "y"}

type DurationString struct {
	value int
	unit  string
}

var InvalidDurationString = DurationString{
	value: 0,
	unit:  "",
}

// GetCutoffTime calculates the exact past timestamp of a DurationString.
func (d *DurationString) Valid() bool {
	valid := (d.unit != "")
	return valid
}

// GetCutoffTime calculates the exact past timestamp of a DurationString.
func (d *DurationString) String() string {
	return fmt.Sprintf("%d%s", d.value, d.unit)
}

// GetCutoffTime calculates the exact past timestamp of a DurationString.
func (d *DurationString) GetCutoffTime() time.Time {
	now := time.Now()

	switch d.unit {
	case "s":
		return now.Add(-time.Duration(d.value) * time.Second)
	case "m":
		return now.Add(-time.Duration(d.value) * time.Minute)
	case "h":
		return now.Add(-time.Duration(d.value) * time.Hour)
	case "d":
		return now.AddDate(0, 0, -d.value) // Handles calendar days safely
	case "w":
		return now.AddDate(0, 0, -(d.value * 7)) // 1 week = exactly 7 calendar days
	case "M", "mo":
		return now.AddDate(0, -d.value, 0) // Handles varying month lengths safely
	case "y":
		return now.AddDate(-d.value, 0, 0) // Handles leap years safely
	default:
		return now
	}
}

// ParseDurationString parses a duration string and returns a valid DurationString struct.
// A duration string represents a length of time. It combines a positive numeric value with a single-character time unit suffix.
// For example 2s, 3m, 5h, 7d, 11w, 13M (or 13mo) or 17y.
func ParseDurationString(str string) (DurationString, error) {
	duration := InvalidDurationString

	// Clean up any accidental leading/trailing whitespace
	str = strings.Trim(str, " \t")

	// Filter out anything that isn't a letter
	text := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r // Keep the character
		}
		return -1 // Drop the character (digits, spaces, punctuation, etc.)
	}, str)

	// Find the index of the unit based on the text
	unitIdx := -1
	for i, unit := range timeUnits {
		if text == unit {
			unitIdx = i
		}
	}
	if unitIdx == -1 {
		return duration, fmt.Errorf("unknown duration string unit: %s", text)
	}

	// Remove the unit text from the given str
	digits := strings.ReplaceAll(str, text, "")

	// Parse the integer from the given str
	value, err := strconv.Atoi(digits)
	if err != nil {
		return duration, err
	}

	// Check negative numbers
	if value < 0 {
		return duration, fmt.Errorf("value can not be negative: %d", value)
	}

	// build the duration
	duration.value = value
	duration.unit = text

	return duration, nil
}
