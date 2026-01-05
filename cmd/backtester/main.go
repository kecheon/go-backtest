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
)

func main() {
	// 1. Multi-Symbol Configuration
	symbols := []string{"BTC-USDT-SWAP", "ETH-USDT-SWAP", "SOL-USDT-SWAP", "DOGE-USDT-SWAP"}
	timeframe := "5m"
	months := 12

	// 4. Configure Backtest Engine (Common settings)
	engineCfg := backtest.EngineConfig{
		LookbackPeriod:         288,
		InitialCapital:         1000.0,
		FixedPositionValueUSDT: 1000.0,
		Leverage:               10.0,
	}

	// 5. Configure Default Strategy (Bollinger Bands)
	strategyCfg := backtest.DefaultStrategyConfig{
		StopLossBuffer: 2.0, // 0.5% stop loss
		ADXThreshold:   40.0,
		BBPeriod:       20,
		BBStdDev:       1.5,
		EMAPeriod:      60,
		RSIPeriod:      14,
		RSIOversold:    30.0,
		RSIOverbought:  70.0,
		RSIWeakLong:    55.0,
		RSIWeakShort:   45.0,
	}
	// Fixed strategyCfg above - actually let's re-read config struct to be sure.

	var allTrades []*model.Trade
	var totalInitialCapital float64

	for _, symbol := range symbols {
		fmt.Printf("\n--- Processing %s ---\n", symbol)

		// 2. Download/Load 5m Data
		filename := fmt.Sprintf("%s_%s_%dM.csv", symbol, timeframe, months)
		if _, err := os.Stat(filename); os.IsNotExist(err) {
			filename, err = downloader.FetchAndSave(symbol, timeframe, months)
			if err != nil {
				fmt.Printf("Error downloading %s: %v\n", symbol, err)
				continue
			}
		}
		candles, err := loadCandles(filename)
		if err != nil {
			fmt.Printf("Error loading %s: %v\n", symbol, err)
			continue
		}

		// 3. Download/Load 1H Data (Even if not used by DefaultStrategy, for consistent loading)
		filename1H := fmt.Sprintf("%s_%s_%dM.csv", symbol, "1H", months)
		if _, err := os.Stat(filename1H); os.IsNotExist(err) {
			_, err = downloader.FetchAndSave(symbol, "1H", months)
			if err != nil {
				fmt.Printf("Error downloading 1H %s: %v\n", symbol, err)
				continue
			}
		}
		candles1H, err := loadCandles(filename1H)
		if err != nil {
			fmt.Printf("Error loading 1H %s: %v\n", symbol, err)
			continue
		}

		// 6. Run Backtest for this symbol
		strategy := backtest.NewDefaultStrategy(strategyCfg)
		strategy.SetHigherTimeframeData(candles1H)
		engine := backtest.NewEngine(candles, engineCfg, strategy)
		engine.Run()

		allTrades = append(allTrades, engine.Trades...)
		totalInitialCapital += engineCfg.InitialCapital
		fmt.Printf("Completed %s: %d trades\n", symbol, len(engine.Trades))
	}

	// 7. Report Aggregated Results
	stats := reporting.CalculateStats(allTrades, totalInitialCapital)
	fmt.Printf("\n=== Aggregated Backtest Results (DefaultStrategy - %d Symbols) ===\n", len(symbols))
	fmt.Printf("Initial Capital: $%.2f\n", stats.InitialCapital)
	fmt.Printf("Final Capital:   $%.2f (ROI: %.2f%%)\n", stats.FinalCapital, stats.ROI)
	fmt.Printf("Total Trades: %d (Long: %d, Short: %d)\n", stats.TotalTrades, stats.LongCount, stats.ShortCount)
	fmt.Printf("Win Rate:     %.2f%% (Wins: %d, Losses: %d)\n", stats.WinRate, stats.WinCount, stats.LossCount)
	fmt.Printf("Profit Factor: %.2f\n", stats.ProfitFactor)
	fmt.Printf("Max Drawdown:  %.2f\n", stats.MaxDrawdown)
	fmt.Printf("Avg Win:       %.2f\n", stats.AvgWin)
	fmt.Printf("Avg Loss:      %.2f\n", stats.AvgLoss)
	fmt.Printf("Avg Duration:  %s\n", stats.AvgDuration)

	// Save Logs
	saveTradeLog(allTrades)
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
