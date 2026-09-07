package age

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseDurationString(t *testing.T) {
	// Define the test table
	tests := []struct {
		testName       string
		input          string
		expectedResult DurationString
		expectError    bool
	}{
		// --- Success Cases ---
		{
			testName:       "Standard lowercase minute",
			input:          "5m",
			expectedResult: DurationString{value: 5, unit: "m"},
			expectError:    false,
		},
		{
			testName:       "Standard uppercase Month",
			input:          "2M",
			expectedResult: DurationString{value: 2, unit: "M"},
			expectError:    false,
		},
		{
			testName:       "Multi-character unit",
			input:          "3mo",
			expectedResult: DurationString{value: 3, unit: "mo"},
			expectError:    false,
		},
		{
			testName:       "Large number with hours",
			input:          "168h",
			expectedResult: DurationString{value: 168, unit: "h"},
			expectError:    false,
		},
		{
			testName:       "Input with spaces should handle clean parsing",
			input:          "  12d  ",
			expectedResult: DurationString{value: 12, unit: "d"},
			expectError:    false,
		},

		// --- Failure Cases ---
		{
			testName:       "Missing unit entirely",
			input:          "45",
			expectedResult: DurationString{},
			expectError:    true,
		},
		{
			testName:       "Missing numeric value",
			input:          "w",
			expectedResult: DurationString{},
			expectError:    true,
		},
		{
			testName:       "Unknown unit",
			input:          "5Mh",
			expectedResult: DurationString{},
			expectError:    true,
		},
		{
			testName:       "Completely invalid string",
			input:          "invalid_text",
			expectedResult: DurationString{},
			expectError:    true,
		},
		{
			testName:       "Empty input string",
			input:          "",
			expectedResult: DurationString{},
			expectError:    true,
		},
		{
			testName:       "Negative value logic constraint",
			input:          "-5m",
			expectedResult: DurationString{},
			expectError:    true,
		},
	}

	// Run the test cases
	for _, tt := range tests {
		t.Run(tt.testName, func(t *testing.T) {
			// Act
			actual, err := ParseDurationString(tt.input)

			if tt.expectError {
				require.Error(t, err)
				return // test is done
			} else {
				require.NoError(t, err)
			}

			// No parsing error at this point

			// Assert
			require.NotEmpty(t, actual.unit)
			require.True(t, actual.Valid())

			// Check result structure only if no error was expected
			require.Equal(t, tt.expectedResult.value, actual.value)
			require.Equal(t, tt.expectedResult.unit, actual.unit)
		})
	}
}
