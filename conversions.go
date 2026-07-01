package shippingproviders

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ConvertWeightGramsToKG converts grams to integer kg, rounding up. Minimum 1 kg.
func ConvertWeightGramsToKG(weight float64) int {
	kg := weight / 1000
	result := int(math.Ceil(kg))
	if result < 1 {
		return 1
	}
	return result
}

// NairaStringToKobo parses cost strings like "2500", "2,500.00" to kobo.
func NairaStringToKobo(naira string) (int64, error) {
	cleaned := strings.ReplaceAll(naira, ",", "")
	cleaned = strings.TrimSpace(cleaned)

	val, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(val * 100)), nil
}

var etaRegex = regexp.MustCompile(`(\d+)\s*-\s*(\d+)`)

// ParseETAString parses strings like "2 - 5 day(s)" into (minDays, maxDays).
// Defaults to (3, 7) on parse failure.
func ParseETAString(eta string) (int, int) {
	matches := etaRegex.FindStringSubmatch(eta)
	if len(matches) < 3 {
		return 3, 7
	}
	minD, err1 := strconv.Atoi(matches[1])
	maxD, err2 := strconv.Atoi(matches[2])
	if err1 != nil || err2 != nil {
		return 3, 7
	}
	return minD, maxD
}