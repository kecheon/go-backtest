package backtest

import (
	"testing"
	"go-backtesting/internal/model"
)

func TestArbitrageStrategy_OnCandle(t *testing.T) {
	// Setup Leader Data (BTC)
	// We'll create a scenario where Leader jumps, and Follower lags.
	// 5 candles for history (correlation) + 1 candle for signal
	leaderCandles := []model.Candle{
		{Timestamp: 100, Close: 100.0},
		{Timestamp: 160, Close: 101.0},
		{Timestamp: 220, Close: 102.0},
		{Timestamp: 280, Close: 103.0},
		{Timestamp: 340, Close: 104.0},
		// Jump at index 5
		{Timestamp: 400, Close: 110.0}, // +6.0 (approx 5.7% jump)
	}

	// Setup Follower Data (ETH) - Correlated until index 4
	followerCandles := []model.Candle{
		{Timestamp: 100, Close: 10.0},
		{Timestamp: 160, Close: 10.1},
		{Timestamp: 220, Close: 10.2},
		{Timestamp: 280, Close: 10.3},
		{Timestamp: 340, Close: 10.4},
		// Lagging at index 5
		{Timestamp: 400, Close: 10.5}, // Only small jump
	}

	cfg := ArbitrageStrategyConfig{
		WindowSize:            5,
		CorrelationThreshold:  0.8,
		LeaderSymbol:          "BTC",
		LeaderVolatilityThreshold: 0.05, // 5% jump
		SensitivityBeta:       0.5,
		TakeProfit:            0.05,
		StopLoss:              0.04,
	}

	s := NewArbitrageStrategy(cfg, leaderCandles)
	s.Init(followerCandles)

	// Process index 5
	// Leader jump: 104 -> 110 (delta 6, 5.7%)
	// Follower jump: 10.4 -> 10.5 (delta 0.1, 0.9%)
	// Expected leader delta % = 5.7%
	// Follower delta % = 0.9%
	// Beta check: FollowerDelta < LeaderDelta * Beta ?
	// 0.9 < 5.7 * 0.5 (2.85) -> True.
	// Correlation check: Perfect so far.

	signal, _ := s.OnCandle(5, followerCandles)

	if signal != "Long" {
		t.Errorf("Expected 'Long' signal, got '%s'", signal)
	}
}

func TestArbitrageStrategy_OnExit(t *testing.T) {
	// Setup Leader Data
	leaderCandles := []model.Candle{
		{Timestamp: 100, Close: 100},
		{Timestamp: 160, Close: 100},
	}
	// Follower
	followerCandles := []model.Candle{
		{Timestamp: 100, Close: 100},
		{Timestamp: 160, Close: 105}, // Profit
		{Timestamp: 220, Close: 95},  // Loss
	}

	cfg := ArbitrageStrategyConfig{
		TakeProfit: 0.04, // 4%
		StopLoss:   0.04, // 4%
	}
	s := NewArbitrageStrategy(cfg, leaderCandles)

	trade := &model.Trade{
		EntryPrice: 100,
		Side:       "Long",
		Active:     true,
	}

	// Check Profit
	shouldExit, _, reason := s.OnExit(1, followerCandles, trade)
	if !shouldExit {
		t.Errorf("Expected exit for profit")
	}
	if reason != "TakeProfit" {
		t.Errorf("Expected reason 'TakeProfit', got '%s'", reason)
	}

	// Check Loss
	shouldExit, _, reason = s.OnExit(2, followerCandles, trade)
	if !shouldExit {
		t.Errorf("Expected exit for stop loss")
	}
	if reason != "StopLoss" {
		t.Errorf("Expected reason 'StopLoss', got '%s'", reason)
	}
}
