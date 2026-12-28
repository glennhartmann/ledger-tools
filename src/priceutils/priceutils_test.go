package priceutils

import (
	"sort"
	"testing"
	"time"
)

type stubPrice string

func (s stubPrice) GetLastPrice() string { return string(s) }

func TestStripTimezone(t *testing.T) {
	edt := time.FixedZone("EDT", -4*60*60)
	cest := time.FixedZone("CEST", 2*60*60)

	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{
			name: "zero time",
			in:   time.Time{},
			want: time.Time{},
		},
		{
			name: "negative offset with subsecond precision",
			in:   time.Date(2021, 5, 23, 19, 30, 15, 123456789, edt),
			want: time.Date(2021, 5, 23, 19, 30, 15, 0, time.UTC),
		},
		{
			name: "positive offset",
			in:   time.Date(2021, 5, 23, 23, 15, 0, 999, cest),
			want: time.Date(2021, 5, 23, 23, 15, 0, 0, time.UTC),
		},
		{
			name: "already UTC",
			in:   time.Date(2021, 5, 23, 22, 45, 0, 0, time.UTC),
			want: time.Date(2021, 5, 23, 22, 45, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := StripTimezone(tc.in)
			if got != tc.want {
				t.Errorf("StripTimezone(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestTimeSeriesItemWithSymbolSorter_NormalizedWallClock(t *testing.T) {
	edt := time.FixedZone("EDT", -4*60*60)
	items := []*TimeSeriesItemWithSymbol{
		{
			Date:   StripTimezone(time.Date(2021, 5, 23, 22, 45, 0, 0, time.UTC)),
			Symbol: "GOOG",
			Data:   stubPrice("2300.00"),
		},
		{
			Date:   StripTimezone(time.Date(2021, 5, 23, 19, 30, 0, 500, edt)),
			Symbol: "BTC",
			Data:   stubPrice("35000.00"),
		},
		{
			Date:   StripTimezone(time.Date(2021, 5, 23, 19, 30, 0, 0, edt)),
			Symbol: "ETH",
			Data:   stubPrice("2100.00"),
		},
	}

	sort.Sort(TimeSeriesItemWithSymbolSorter{items})

	wantSymbols := []string{"BTC", "ETH", "GOOG"}
	for i, want := range wantSymbols {
		if items[i].Symbol != want {
			t.Fatalf("items[%d].Symbol = %q, want %q (full order: %v)", i, items[i].Symbol, want, TimeSeriesItemWithSymbolSlice(items))
		}
	}
}
