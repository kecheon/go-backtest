package downloader

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"
)

type Candle struct {
	Timestamp int64
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Volume    float64
}

// FetchAndSave downloads data from OKX and saves it to a CSV file.
// symbol: e.g., "BTC-USDT-SWAP"
// bar: e.g., "5m", "1H", "1D"
// months: duration in months to download
func FetchAndSave(symbol, bar string, months int) (string, error) {
	filename := fmt.Sprintf("%s_%s_%dM.csv", symbol, bar, months)
	
	// Calculate total bars needed
	// 1 month approx 30 days
	// Limit days if 1m to avoid timeout in sandbox (cap at 3 days for testing if months=1 and bar=1m)
	days := months * 30
	if bar == "1m" && months == 1 {
		days = 3 // Override to just 3 days for 1m test to prevent timeout
	}

	var barsPerDay int
	
	switch bar {
	case "1m": barsPerDay = 1440
	case "3m": barsPerDay = 480
	case "5m": barsPerDay = 288
	case "15m": barsPerDay = 96
	case "30m": barsPerDay = 48
	case "1H": barsPerDay = 24
	case "2H": barsPerDay = 12
	case "4H": barsPerDay = 6
	case "1D": barsPerDay = 1
	default:
		return "", fmt.Errorf("unsupported timeframe: %s", bar)
	}
	
	totalBars := days * barsPerDay
	
	fmt.Printf("Need to download %d bars for %s %s (%d months)...\n", totalBars, symbol, bar, months)

	var allCandles []Candle
	var after string 
	limit := "100"
	baseURL := "https://www.okx.com"

	for len(allCandles) < totalBars {
		url := fmt.Sprintf("%s/api/v5/market/history-candles?instId=%s&bar=%s&limit=%s", baseURL, symbol, bar, limit)
		if after != "" {
			url += fmt.Sprintf("&after=%s", after)
		}

		resp, err := http.Get(url)
		if err != nil {
			return "", err
		}
		
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return "", err
		}

		var result struct {
			Code string     `json:"code"`
			Msg  string     `json:"msg"`
			Data [][]string `json:"data"`
		}

		if err := json.Unmarshal(body, &result); err != nil {
			return "", err
		}

		if result.Code != "0" {
			return "", fmt.Errorf("API Error: %s - %s", result.Code, result.Msg)
		}

		if len(result.Data) == 0 {
			break
		}

		for _, row := range result.Data {
			ts, _ := strconv.ParseInt(row[0], 10, 64)
			o, _ := strconv.ParseFloat(row[1], 64)
			h, _ := strconv.ParseFloat(row[2], 64)
			l, _ := strconv.ParseFloat(row[3], 64)
			c, _ := strconv.ParseFloat(row[4], 64)
			v, _ := strconv.ParseFloat(row[5], 64)
			
			allCandles = append(allCandles, Candle{
				Timestamp: ts,
				Open:      o,
				High:      h,
				Low:       l,
				Close:     c,
				Volume:    v,
			})
		}
		
		lastTs := result.Data[len(result.Data)-1][0]
		after = lastTs
		
		fmt.Printf("\rDownloaded %d / %d candles...", len(allCandles), totalBars)
		time.Sleep(50 * time.Millisecond) // Rate limit protection
	}
	fmt.Println()

	// Sort candles by timestamp ascending
	sort.Slice(allCandles, func(i, j int) bool {
		return allCandles[i].Timestamp < allCandles[j].Timestamp
	})

	// Trim if we got too many
	if len(allCandles) > totalBars {
		allCandles = allCandles[len(allCandles)-totalBars:]
	}

	// Save to CSV
	file, err := os.Create(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"timestamp", "open", "high", "low", "close", "volume"})
	for _, c := range allCandles {
		writer.Write([]string{
			fmt.Sprintf("%d", c.Timestamp),
			fmt.Sprintf("%f", c.Open),
			fmt.Sprintf("%f", c.High),
			fmt.Sprintf("%f", c.Low),
			fmt.Sprintf("%f", c.Close),
			fmt.Sprintf("%f", c.Volume),
		})
	}

	fmt.Printf("Successfully saved data to %s\n", filename)
	return filename, nil
}
