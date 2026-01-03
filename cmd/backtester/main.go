package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"go-backtesting/internal/backtest"
	"go-backtesting/internal/model"
	"go-backtesting/internal/reporting"
	"strconv"
	"time"
)

func main() {
	// 1. Load Data
	candles, err := loadCandles("btc_5m_1y.csv")
	if err != nil {
		fmt.Println("Error loading data:", err)
		return
	}
	fmt.Printf("Loaded %d candles\n", len(candles))

	if len(candles) > 0 {
		start := time.Unix(candles[0].Timestamp/1000, 0)
		end := time.Unix(candles[len(candles)-1].Timestamp/1000, 0)
		fmt.Printf("Data Range: %s to %s\n", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	// 2. Configure Strategy (Scalping Setup)
	cfg := backtest.Config{
		LookbackPeriod: 288,   // 1 day (24 * 12)
		StopLossBuffer: 0.5,   // 0.5% stop loss
		Leverage:       10.0,  // 10x Leverage
		
		// ADX Filter (Set to 100.0 to disable, or 30.0 to enable)
		// For high frequency: disable or set very high
		ADXThreshold:   100.0, 
		
		// Indicator Settings
		BBPeriod:   20,
		BBStdDev:   1.5,
		EMAPeriod:  50,
		RSIPeriod:  14,
		
		// Strategy Thresholds
		RSIOversold:   30.0,
		RSIOverbought: 70.0,
		RSIWeakLong:   55.0,
		RSIWeakShort:  45.0,
	}

	// 3. Run Backtest
	engine := backtest.NewEngine(candles, cfg)
	fmt.Println("Running backtest...")
	engine.Run()

	// 4. Report Results
	stats := reporting.CalculateStats(engine.Trades)
	fmt.Printf("\n=== Backtest Results ===\n")
	fmt.Printf("Total Trades: %d (Long: %d, Short: %d)\n", stats.TotalTrades, stats.LongCount, stats.ShortCount)
	fmt.Printf("Win Rate:     %.2f%% (Wins: %d, Losses: %d)\n", stats.WinRate, stats.WinCount, stats.LossCount)
	fmt.Printf("Profit Factor: %.2f\n", stats.ProfitFactor)
	fmt.Printf("Total PnL:     %.2f\n", stats.TotalPnL)
	fmt.Printf("Max Drawdown:  %.2f\n", stats.MaxDrawdown)
	fmt.Printf("Avg Win:       %.2f\n", stats.AvgWin)
	fmt.Printf("Avg Loss:      %.2f\n", stats.AvgLoss)
	fmt.Printf("Max Consec Wins:   %d\n", stats.MaxConsecutiveWins)
	fmt.Printf("Max Consec Losses: %d\n", stats.MaxConsecutiveLosses)
	fmt.Printf("Avg Duration:      %s\n", stats.AvgDuration)

	// Save Logs
	saveTradeLog(engine.Trades)
	
	// Save Chart
	err = reporting.GenerateHTMLChart(candles, engine.Trades, "chart.html")
	if err != nil {
		fmt.Println("Error saving chart:", err)
	} else {
		fmt.Println("Chart saved to chart.html")
	}
}

func loadCandles(path string) ([]model.Candle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}

	var candles []model.Candle
	for i, row := range records {
		if i == 0 { continue } // Header
		
		ts, _ := strconv.ParseInt(row[0], 10, 64)
		o, _ := strconv.ParseFloat(row[1], 64)
		h, _ := strconv.ParseFloat(row[2], 64)
		l, _ := strconv.ParseFloat(row[3], 64)
		c, _ := strconv.ParseFloat(row[4], 64)
		v, _ := strconv.ParseFloat(row[5], 64)

		candles = append(candles, model.Candle{
			Timestamp: ts,
			Open:      o,
			High:      h,
			Low:       l,
			Close:     c,
			Volume:    v,
		})
	}
	return candles, nil
}

func saveTradeLog(trades []*model.Trade) {
	f, _ := os.Create("trades.csv")
	defer f.Close()
	
	fmt.Fprintln(f, "ID,Side,EntryTime,EntryPrice,ExitTime,ExitPrice,PnL,Reason,Pattern")
	for _, t := range trades {
		fmt.Fprintf(f, "%d,%s,%d,%.2f,%d,%.2f,%.2f,%s,%s\n",
			t.ID, t.Side, t.EntryTime, t.EntryPrice, t.ExitTime, t.ExitPrice, t.PnL, t.Reason, t.EntryPattern)
	}
}
