package shippingproviders

import "testing"

func TestConvertWeightGramsToKG(t *testing.T) {
	tests := []struct {
		name   string
		weight float64
		want   int
	}{
		{"500g rounds up to 1", 500, 1},
		{"1500g rounds up to 2", 1500, 2},
		{"0.1g minimum 1", 0.1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ConvertWeightGramsToKG(tt.weight)
			if got != tt.want {
				t.Errorf("ConvertWeightGramsToKG(%v) = %v, want %v", tt.weight, got, tt.want)
			}
		})
	}
}

func TestNairaStringToKobo(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"integer", "2500", 250000, false},
		{"with commas", "2,500", 250000, false},
		{"with decimals", "2500.00", 250000, false},
		{"with commas and decimals", "2,500.50", 250050, false},
		{"small amount", "50", 5000, false},
		{"zero", "0", 0, false},
		{"invalid", "abc", 0, true},
		{"with spaces", " 1500 ", 150000, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NairaStringToKobo(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("NairaStringToKobo(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("NairaStringToKobo(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseETAString(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantMin int
		wantMax int
	}{
		{"normal", "2 - 5 day(s)", 2, 5},
		{"no spaces", "3-7 days", 3, 7},
		{"single digit", "1 - 3 day(s)", 1, 3},
		{"large range", "10 - 14 day(s)", 10, 14},
		{"unparseable defaults", "unknown", 3, 7},
		{"empty defaults", "", 3, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotMin, gotMax := ParseETAString(tt.input)
			if gotMin != tt.wantMin || gotMax != tt.wantMax {
				t.Errorf("ParseETAString(%q) = (%v, %v), want (%v, %v)", tt.input, gotMin, gotMax, tt.wantMin, tt.wantMax)
			}
		})
	}
}