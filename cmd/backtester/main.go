package main

import (
	"encoding/csv"
	"fmt"
	"go-backtesting/internal/backtest"
	"go-backtesting/internal/downloader"
	"go-backtesting/internal/model"
	"go-backtesting/internal/reporting"
	"os"
	"strconv"
	"time"
)

func main() {
	// 1. Data Configuration
	dataCfg := struct {
		Symbol    string
		Timeframe string
		Months    int
	}{
		Symbol:    "BTC-USDT-SWAP",
		Timeframe: "5m",
		Months:    12, // 1 Year
	}

	// 2. Check or Download Data
	filename := fmt.Sprintf("%s_%s_%dM.csv", dataCfg.Symbol, dataCfg.Timeframe, dataCfg.Months)
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		fmt.Printf("Data file %s not found. Downloading...\n", filename)
		filename, err = downloader.FetchAndSave(dataCfg.Symbol, dataCfg.Timeframe, dataCfg.Months)
		if err != nil {
			fmt.Println("Error downloading data:", err)
			return
		}
	}

	// 3. Load 5m Data
	candles, err := loadCandles(filename)
	if err != nil {
		fmt.Println("Error loading data:", err)
		return
	}
	fmt.Printf("Loaded %d candles (5m) from %s\n", len(candles), filename)

	// 3b. Load or Download 1H Data for trend filter
	filename1H := fmt.Sprintf("%s_%s_%dM.csv", dataCfg.Symbol, "1H", dataCfg.Months)
	if _, err := os.Stat(filename1H); os.IsNotExist(err) {
		fmt.Printf("1H Data file %s not found. Downloading...\n", filename1H)
		filename1H, err = downloader.FetchAndSave(dataCfg.Symbol, "1H", dataCfg.Months)
		if err != nil {
			fmt.Println("Error downloading 1H data:", err)
			return
		}
	}
	candles1H, err := loadCandles(filename1H)
	if err != nil {
		fmt.Println("Error loading 1H data:", err)
		return
	}
	fmt.Printf("Loaded %d candles (1H) from %s\n", len(candles1H), filename1H)

	if len(candles) > 0 {
		start := time.Unix(candles[0].Timestamp/1000, 0)
		end := time.Unix(candles[len(candles)-1].Timestamp/1000, 0)
		fmt.Printf("Data Range: %s to %s\n", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	// 4. Configure Backtest Engine
	engineCfg := backtest.EngineConfig{
		LookbackPeriod:         288,    // 1 day (24 * 12)
		InitialCapital:         1000.0, // Start with $10,000
		FixedPositionValueUSDT: 1000.0, // Always trade 			,000 worth (Margin = 1000/Lev)
		Leverage:               10.0,   // 20x Leverage (Margin $50)
	}

	// 5. Configure MACD Strategy
	macdCfg := backtest.MACDStrategyConfig{
		FastPeriod:       12,
		SlowPeriod:       26,
		SignalPeriod:     9,
		StopLossBuffer:   1.5,
		TakeProfitBuffer: 1.5,
		VolumePeriod:     20,
		MinVolMult:       1.1,
		ZScorePeriod:     20,
		ZScoreThreshold:  1.5,
		ADXThreshold:     35.0,
	}
	strategy := backtest.NewMACDStrategy(macdCfg)
	strategy.SetHigherTimeframeData(candles1H)

	// 6. Run Backtest
	engine := backtest.NewEngine(candles, engineCfg, strategy)
	fmt.Println("Running backtest with MACD Strategy...")
	engine.Run()

	// 7. Report Results
	stats := reporting.CalculateStats(engine.Trades, engineCfg.InitialCapital)
	fmt.Printf("\n=== Backtest Results ===\n")
	fmt.Printf("Initial Capital: $%.2f\n", stats.InitialCapital)
	fmt.Printf("Final Capital:   $%.2f (ROI: %.2f%%)\n", stats.FinalCapital, stats.ROI)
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
		if i == 0 {
			continue
		} // Header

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
