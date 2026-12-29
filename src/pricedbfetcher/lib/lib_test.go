package lib

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glennhartmann/ledger-tools/src/alphavantage"
	"github.com/glennhartmann/ledger-tools/src/coinbase"
	"github.com/glennhartmann/ledger-tools/src/pricedb"
	"github.com/glennhartmann/ledger-tools/src/questrade"
)

func TestConnFetchOptionalSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case r.URL.Path == "/exchange-rates" && query.Get("currency") == "BTC":
			fmt.Fprint(w, `{"data":{"currency":"BTC","rates":{"CAD":"35000.00"}}}`)
		case r.URL.Path == "/query" && query.Get("symbol") == "ABC" && query.Get("apikey") == "test":
			fmt.Fprint(w, `{"Meta Data":{"2. Symbol":"ABC"},"Time Series (Daily)":{"2021-05-23":{"4. close":"2.50"}}}`)
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	const existing = "P 2021/05/22 22:45:00 OLD  $1.00\n"
	for _, tc := range []struct {
		name        string
		config      string
		withKey     bool
		wantOutput  string
		wantMissing string
	}{
		{name: "no services", config: `{}`, wantOutput: existing},
		{name: "empty services", config: `{"alphavantage":{},"questrade":{"market_symbols":[]},"coinbase":null}`, wantOutput: existing},
		{
			name:       "Coinbase only",
			config:     `{"coinbase":{"currencies":["BTC"]}}`,
			wantOutput: existing + "\nP 2021/05/23 12:00:00 BTC  $35000.00\n",
		},
		{
			name:       "Alpha Vantage only",
			config:     `{"alphavantage":{"stock_symbols":["ABC"]}}`,
			withKey:    true,
			wantOutput: existing + "\nP 2021/05/23 22:45:00 ABC  $2.50\n",
		},
		{name: "stocks", config: `{"alphavantage":{"stock_symbols":["ABC"]}}`, wantMissing: "key"},
		{name: "forex", config: `{"alphavantage":{"forex_symbols":["GBP"]}}`, wantMissing: "key"},
		{name: "crypto", config: `{"alphavantage":{"cryptocurrency_symbols":["ETH"]}}`, wantMissing: "key"},
		{name: "market prices need only a token", config: `{"questrade":{"market_symbols":["XBAL"]}}`, wantMissing: "token"},
		{name: "positions need accounts", config: `{"questrade":{"position_symbols":["POS"]}}`, wantMissing: "accounts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c := &Conn{
				ConfigFile:                  filepath.Join(dir, "config"),
				PriceDBFile:                 filepath.Join(dir, "price.db"),
				OutFile:                     filepath.Join(dir, "out"),
				AlphavantageBaseURL:         server.URL + "/query",
				AlphavantageBackoffRetry:    1,
				AlphavantageAPIKeyFile:      filepath.Join(dir, "key"),
				QuestradeTokenFile:          filepath.Join(dir, "token"),
				QuestradeAccountNumbersFile: filepath.Join(dir, "accounts"),
				CoinbaseBaseURL:             server.URL + "/exchange-rates?currency=",
				CloseTime:                   pricedb.DefaultCloseTime,
				Now:                         time.Date(2021, 5, 23, 12, 0, 0, 0, time.UTC),
			}
			if err := os.WriteFile(c.ConfigFile, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(c.PriceDBFile, []byte(existing), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.withKey {
				if err := os.WriteFile(c.AlphavantageAPIKeyFile, []byte("test"), 0600); err != nil {
					t.Fatal(err)
				}
			}

			err := c.Fetch()
			if tc.wantMissing != "" {
				var pathErr *os.PathError
				if !errors.As(err, &pathErr) || pathErr.Path != filepath.Join(dir, tc.wantMissing) {
					t.Fatalf("Fetch() = %v, want error reading %s", err, tc.wantMissing)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(c.OutFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.wantOutput {
				t.Errorf("got %q, want %q", got, tc.wantOutput)
			}
		})
	}
}

func TestResolvedConnFetch_SectionSortingWithTimezoneOffsets(t *testing.T) {
	edt := time.FixedZone("EDT", -4*60*60)
	cest := time.FixedZone("CEST", 2*60*60)

	tests := []struct {
		name       string
		now        time.Time
		existingDB []string
		wantLines  []string
	}{
		{
			name: "negative offset evening run sorts before close time",
			// 19:30:00 -04:00 is 23:30:00 UTC, which previously sorted after 22:45:00 UTC.
			now: time.Date(2021, 5, 23, 19, 30, 0, 456789000, edt),
			existingDB: []string{
				"P 2021/05/22 22:45:00 XBAL  $25.000000",
				"P 2021/05/23 18:00:00 BTC   $34000.00",
			},
			wantLines: []string{
				"P 2021/05/22 22:45:00 XBAL  $25.000000",
				"",
				"P 2021/05/23 18:00:00 BTC   $34000.00",
				"",
				"P 2021/05/23 19:30:00 BTC   $35000.00",
				"P 2021/05/23 19:30:00 POS   $10.500000",
				"",
				"P 2021/05/23 22:45:00 XBAL  $26.000000",
			},
		},
		{
			name: "negative offset matching close time in UTC does not interleave sections",
			// 18:45:00 -04:00 equals 22:45:00 UTC.
			now: time.Date(2021, 5, 23, 18, 45, 0, 0, edt),
			wantLines: []string{
				"P 2021/05/23 18:45:00 BTC   $35000.00",
				"P 2021/05/23 18:45:00 POS   $10.500000",
				"",
				"P 2021/05/23 22:45:00 XBAL  $26.000000",
			},
		},
		{
			name: "positive offset after close time sorts after close time",
			// 23:15:00 +02:00 is 21:15:00 UTC, which previously sorted before 22:45:00 UTC.
			now: time.Date(2021, 5, 23, 23, 15, 0, 0, cest),
			wantLines: []string{
				"P 2021/05/23 22:45:00 XBAL  $26.000000",
				"",
				"P 2021/05/23 23:15:00 BTC   $35000.00",
				"P 2021/05/23 23:15:00 POS   $10.500000",
			},
		},
		{
			name: "exact close time with subsecond precision merges into single section",
			now:  time.Date(2021, 5, 23, 22, 45, 0, 500000000, edt),
			wantLines: []string{
				"P 2021/05/23 22:45:00 BTC   $35000.00",
				"P 2021/05/23 22:45:00 POS   $10.500000",
				"P 2021/05/23 22:45:00 XBAL  $26.000000",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var qtServer *httptest.Server
			qtServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasPrefix(r.URL.Path, "/oauth2/token"):
					fmt.Fprintf(w, "{\"access_token\":\"tok\",\"token_type\":\"Bearer\",\"expires_in\":1800,\"refresh_token\":\"ref\",\"api_server\":\"%s/\"}", qtServer.URL)
				case r.URL.Path == "/v1/symbols/search":
					fmt.Fprint(w, "{\"symbols\":[{\"symbol\":\"XBAL\",\"symbolId\":1}]}")
				case r.URL.Path == "/v1/markets/candles/1":
					fmt.Fprint(w, "{\"candles\":[{\"start\":\"2021-05-23T00:00:00.000000-04:00\",\"close\":26.0}]}")
				case r.URL.Path == "/v1/accounts/12345/positions":
					fmt.Fprint(w, "{\"positions\":[{\"symbol\":\"POS\",\"currentPrice\":10.5}]}")
				default:
					http.NotFound(w, r)
				}
			}))
			defer qtServer.Close()

			cbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "{\"data\":{\"currency\":\"BTC\",\"rates\":{\"CAD\":\"35000.00\",\"USD\":\"29000.00\"}}}")
			}))
			defer cbServer.Close()

			tmpDir := t.TempDir()
			tokenFile := filepath.Join(tmpDir, "token")
			if err := os.WriteFile(tokenFile, []byte("initial-token"), 0600); err != nil {
				t.Fatalf("WriteFile(token): %v", err)
			}
			outPath := filepath.Join(tmpDir, "price.db")

			rc := &ResolvedConn{
				Conf: &Config{
					StartDate:          "2021-05-01",
					AlphavantageConfig: &alphavantage.Config{},
					QuestradeConfig: &questrade.Config{
						MarketSymbols:   []string{"XBAL"},
						PositionSymbols: []string{"POS"},
					},
					CoinbaseConfig: &coinbase.Config{
						Currencies: []string{"BTC"},
					},
					Commodity: map[string]*CommodityConfig{},
				},
				StartDate:               time.Date(2021, 5, 1, 0, 0, 0, 0, time.UTC),
				CloseTime:               pricedb.DefaultCloseTime,
				PriceDBData:             tc.existingDB,
				OutFileOpen:             func() (*os.File, error) { return os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600) },
				OutFileClose:            func(f *os.File) { f.Close() },
				QuestradeOAuthURLFmt:    qtServer.URL + "/oauth2/token?refresh_token=%s",
				QuestradeTokenFile:      tokenFile,
				QuestradeAccountNumbers: []string{"12345"},
				Now:                     tc.now,
				CoinbaseBaseURL:         cbServer.URL + "/exchange-rates?currency=",
			}

			if err := rc.Fetch(); err != nil {
				t.Fatalf("Fetch() returned error: %+v", err)
			}

			gotBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile(outPath): %v", err)
			}
			want := strings.Join(tc.wantLines, "\n") + "\n"
			if string(gotBytes) != want {
				t.Errorf("output mismatch:\ngot:\n%s\nwant:\n%s", string(gotBytes), want)
			}
		})
	}
}
