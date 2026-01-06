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
	// 1. Configuration
	// Switching to 1m data as per Arbitrage Strategy requirements
	timeframe := "1m"
	months := 1 // Reduced to 1 month for faster testing

	leaderSymbol := "BTC-USDT-SWAP"
	followerSymbols := []string{"ETH-USDT-SWAP", "SOL-USDT-SWAP", "DOGE-USDT-SWAP"}

	// Engine Configuration
	engineCfg := backtest.EngineConfig{
		LookbackPeriod:         60, // 60 minutes lookback
		InitialCapital:         1000.0,
		FixedPositionValueUSDT: 1000.0,
		Leverage:               10.0,
	}

	// Arbitrage Strategy Configuration
	arbitrageCfg := backtest.ArbitrageStrategyConfig{
		WindowSize:                10,   // 10 minutes correlation
		CorrelationThreshold:      0.85,
		LeaderSymbol:              leaderSymbol,
		LeaderVolatilityThreshold: 0.0015, // 0.15% sudden change
		SensitivityBeta:           0.6,
		TakeProfit:                0.005, // 0.5%
		StopLoss:                  0.004, // 0.4%
		MaxHoldCandles:            30,    // 30 minutes max hold (originally 30s for 1s data, adapted)
	}

	// 2. Load Leader Data (BTC)
	fmt.Printf("Loading Leader Data: %s...\n", leaderSymbol)
	leaderCandles, err := getCandles(leaderSymbol, timeframe, months)
	if err != nil {
		fmt.Printf("Failed to load leader data: %v\n", err)
		return
	}
	fmt.Printf("Loaded %d candles for Leader\n", len(leaderCandles))

	var allTrades []*model.Trade
	var totalInitialCapital float64

	// 3. Process Followers
	for _, symbol := range followerSymbols {
		fmt.Printf("\n--- Processing Follower: %s ---\n", symbol)

		followerCandles, err := getCandles(symbol, timeframe, months)
		if err != nil {
			fmt.Printf("Error loading %s: %v\n", symbol, err)
			continue
		}

		// Initialize Arbitrage Strategy
		strategy := backtest.NewArbitrageStrategy(arbitrageCfg, leaderCandles)

		// Run Engine
		engine := backtest.NewEngine(followerCandles, engineCfg, strategy)
		engine.Run()

		allTrades = append(allTrades, engine.Trades...)
		totalInitialCapital += engineCfg.InitialCapital
		fmt.Printf("Completed %s: %d trades\n", symbol, len(engine.Trades))
	}

	// 4. Report Aggregated Results
	if len(allTrades) > 0 {
		stats := reporting.CalculateStats(allTrades, totalInitialCapital)
		fmt.Printf("\n=== Aggregated Backtest Results (ArbitrageStrategy - %d Followers) ===\n", len(followerSymbols))
		fmt.Printf("Initial Capital: $%.2f\n", stats.InitialCapital)
		fmt.Printf("Final Capital:   $%.2f (ROI: %.2f%%)\n", stats.FinalCapital, stats.ROI)
		fmt.Printf("Total Trades: %d (Long: %d, Short: %d)\n", stats.TotalTrades, stats.LongCount, stats.ShortCount)
		fmt.Printf("Win Rate:     %.2f%% (Wins: %d, Losses: %d)\n", stats.WinRate, stats.WinCount, stats.LossCount)
		fmt.Printf("Profit Factor: %.2f\n", stats.ProfitFactor)
		fmt.Printf("Max Drawdown:  %.2f\n", stats.MaxDrawdown)
		fmt.Printf("Avg Win:       %.2f\n", stats.AvgWin)
		fmt.Printf("Avg Loss:      %.2f\n", stats.AvgLoss)
		fmt.Printf("Avg Duration:  %s\n", stats.AvgDuration)

		saveTradeLog(allTrades)
	} else {
		fmt.Println("No trades generated.")
	}
}

func getCandles(symbol, timeframe string, months int) ([]model.Candle, error) {
	filename := fmt.Sprintf("%s_%s_%dM.csv", symbol, timeframe, months)
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		filename, err = downloader.FetchAndSave(symbol, timeframe, months)
		if err != nil {
			return nil, err
		}
	}
	return loadCandles(filename)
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
