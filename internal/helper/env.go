package helper

import (
	"log"
	"os"
	"strconv"
	"sync"
)

// reportedSettings holds the invalid settings that are in the log. Some limits are
// read with each request, and one line is enough.
var reportedSettings sync.Map

// envNumber reads a number. An unset variable gives the default, and so does an
// invalid value, which is also written to the log.
func envNumber[T int | float64](key string, defaultVal T, parse func(string) (T, error), valid func(T) bool) T {
	text := os.Getenv(key)
	if text == "" {
		return defaultVal
	}
	number, err := parse(text)
	if err == nil && valid(number) {
		return number
	}
	if _, reported := reportedSettings.LoadOrStore(key+"="+text, true); !reported {
		// The value comes from the environment of the operator.
		// #nosec G706
		log.Printf("Warning: %s=%q is not a valid value. The default %v is used", key, text, defaultVal)
	}
	return defaultVal
}

// GetEnvAsInt gets environment variable as integer with default fallback
func GetEnvAsInt(key string, defaultVal int) int {
	return envNumber(key, defaultVal, strconv.Atoi, func(int) bool { return true })
}

// GetEnvAsPositiveInt gets environment variable as integer, falling back to
// defaultVal when the variable is unset, unparsable, or not greater than zero.
func GetEnvAsPositiveInt(key string, defaultVal int) int {
	return envNumber(key, defaultVal, strconv.Atoi, func(n int) bool { return n > 0 || n == defaultVal })
}

// GetEnvAsFloatInRange gets environment variable as float64, falling back to
// defaultVal when the variable is unset, unparsable, or outside [minVal, maxVal].
func GetEnvAsFloatInRange(key string, defaultVal, minVal, maxVal float64) float64 {
	parse := func(text string) (float64, error) { return strconv.ParseFloat(text, 64) }
	return envNumber(key, defaultVal, parse, func(n float64) bool { return n >= minVal && n <= maxVal })
}
