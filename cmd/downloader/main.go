package main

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

// Candle represents OHLCV data
type Candle struct {
	Timestamp int64
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Volume    float64
}

const (
	baseURL   = "https://www.okx.com"
	instId    = "BTC-USDT-SWAP"
	bar       = "5m"
	limit     = "100" 
	totalBars = 105120   // 365 days * 24 hours * 12 (5m bars)
)

func main() {
	fmt.Println("Starting OKX Data Download (BTC 5m Scalping - 1 YEAR)...")

	var allCandles []Candle
	var after string 

	for len(allCandles) < totalBars {
		// Use history-candles for older data
		url := fmt.Sprintf("%s/api/v5/market/history-candles?instId=%s&bar=%s&limit=%s", baseURL, instId, bar, limit)
		if after != "" {
			url += fmt.Sprintf("&after=%s", after)
		}

		resp, err := http.Get(url)
		if err != nil {
			panic(err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			panic(err)
		}

		var result struct {
			Code string     `json:"code"`
			Msg  string     `json:"msg"`
			Data [][]string `json:"data"`
		}

		if err := json.Unmarshal(body, &result); err != nil {
			panic(err)
		}

		if result.Code != "0" {
			panic(fmt.Sprintf("API Error: %s - %s", result.Code, result.Msg))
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
		time.Sleep(100 * time.Millisecond) // Faster requests for big data
	}

	sort.Slice(allCandles, func(i, j int) bool {
		return allCandles[i].Timestamp < allCandles[j].Timestamp
	})

	if len(allCandles) > totalBars {
		allCandles = allCandles[len(allCandles)-totalBars:]
	}

	// Save to CSV
	file, err := os.Create("btc_5m_1y.csv")
	if err != nil {
		panic(err)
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

	fmt.Printf("\nSuccessfully saved %d candles to btc_5m_1y.csv\n", len(allCandles))
}
