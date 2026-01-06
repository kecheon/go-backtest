package backtest

import (
	"fmt"
	"go-backtesting/internal/analysis"
	"go-backtesting/internal/model"
)

type ArbitrageStrategyConfig struct {
	WindowSize                int     // Number of candles for correlation (e.g. 5 for 5 minutes)
	CorrelationThreshold      float64 // Minimum correlation to enter (e.g. 0.85)
	LeaderSymbol              string
	LeaderVolatilityThreshold float64 // % change required in leader (e.g. 0.0015 for 0.15%)
	SensitivityBeta           float64 // Sensitivity coeff (0.5 ~ 0.7)
	TakeProfit                float64 // Fixed Take Profit % (e.g. 0.005)
	StopLoss                  float64 // Fixed Stop Loss % (e.g. 0.004)
	MaxHoldCandles            int     // Time-based stop (e.g. 30 candles)
}

type ArbitrageStrategy struct {
	Config        ArbitrageStrategyConfig
	LeaderCandles []model.Candle
	// Map timestamp to index for O(1) lookup of leader candles
	LeaderMap     map[int64]int
}

func NewArbitrageStrategy(cfg ArbitrageStrategyConfig, leaderData []model.Candle) *ArbitrageStrategy {
	s := &ArbitrageStrategy{
		Config:        cfg,
		LeaderCandles: leaderData,
		LeaderMap:     make(map[int64]int),
	}
	for i, c := range leaderData {
		s.LeaderMap[c.Timestamp] = i
	}
	return s
}

func (s *ArbitrageStrategy) Init(candles []model.Candle) {
	// Pre-calculation if needed
}

func (s *ArbitrageStrategy) SetHigherTimeframeData(candles []model.Candle) {
	// Not used
}

func (s *ArbitrageStrategy) OnCandle(i int, candles []model.Candle) (string, string) {
	if i < s.Config.WindowSize {
		return "", ""
	}

	currentCandle := candles[i]
	prevCandle := candles[i-1]

	// Get Leader Data aligned by time
	leaderIdx, ok := s.LeaderMap[currentCandle.Timestamp]
	if !ok || leaderIdx == 0 {
		return "", ""
	}
	leaderIdxPrev, okPrev := s.LeaderMap[prevCandle.Timestamp]
	if !okPrev {
		return "", ""
	}

	// 1. Calculate Correlation (Window)
	// We need 'WindowSize' samples ending at i-1 or i?
	// The requirement implies we check correlation "Real-time".
	// Let's check correlation of the LAST 'WindowSize' closed candles including current?
	// Usually correlation is historical. Let's use [i-WindowSize+1 : i+1]

	// Ensure we have enough data points both sides
	if leaderIdx < s.Config.WindowSize-1 {
		return "", ""
	}

	leaderSeries := make([]float64, s.Config.WindowSize)
	followerSeries := make([]float64, s.Config.WindowSize)

	for j := 0; j < s.Config.WindowSize; j++ {
		// Taking data from i-(WindowSize-1)+j to i
		// actually let's just take the last N candles.
		idx := i - (s.Config.WindowSize - 1) + j
		followerSeries[j] = candles[idx].Close

		// Find matching leader candle for this follower timestamp
		ts := candles[idx].Timestamp
		lIdx, found := s.LeaderMap[ts]
		if !found {
			// If missing data, abort
			return "", ""
		}
		leaderSeries[j] = s.LeaderCandles[lIdx].Close
	}

	correlation := analysis.CalculatePearsonCorrelation(leaderSeries, followerSeries)
	if correlation < s.Config.CorrelationThreshold {
		return "", ""
	}

	// 2. Leader Volatility Signal (Instant change)
	// Check change between current and previous candle
	currLeader := s.LeaderCandles[leaderIdx]
	prevLeader := s.LeaderCandles[leaderIdxPrev]

	leaderChangePct := (currLeader.Close - prevLeader.Close) / prevLeader.Close
	followerChangePct := (currentCandle.Close - prevCandle.Close) / prevCandle.Close

	// Long Signal
	if leaderChangePct >= s.Config.LeaderVolatilityThreshold {
		// 3. Lag Check
		// Condition: Follower change < Leader change * Beta
		if followerChangePct < leaderChangePct*s.Config.SensitivityBeta {
			return "Long", fmt.Sprintf("LeaderJump: %.2f%%, Lag: %.2f%%, Corr: %.2f", leaderChangePct*100, followerChangePct*100, correlation)
		}
	}

	// Short Signal (Inverse)
	if leaderChangePct <= -s.Config.LeaderVolatilityThreshold {
		// Condition: Follower change > Leader change * Beta (since both negative)
		// e.g. Leader -2%, Beta 0.5 -> Threshold -1%. Follower -0.5% (>-1%) -> Lagging
		if followerChangePct > leaderChangePct*s.Config.SensitivityBeta {
			return "Short", fmt.Sprintf("LeaderDrop: %.2f%%, Lag: %.2f%%, Corr: %.2f", leaderChangePct*100, followerChangePct*100, correlation)
		}
	}

	return "", ""
}

func (s *ArbitrageStrategy) OnExit(i int, candles []model.Candle, trade *model.Trade) (bool, float64, string) {
	if i < 0 || i >= len(candles) {
		return false, 0.0, ""
	}
	currentCandle := candles[i]

	// 1. Time-based Stop (Scalping)
	// If trade has been active for more than MaxHoldCandles
	candlesHeld := (currentCandle.Timestamp - trade.EntryTime) / 60000 // approx minutes
	if s.Config.MaxHoldCandles > 0 && int(candlesHeld) >= s.Config.MaxHoldCandles {
		// Close at market
		return true, currentCandle.Close, "TimeLimit"
	}

	// 2. Price-based SL/TP
	if trade.Side == "Long" {
		// Stop Loss
		if currentCandle.Close <= trade.EntryPrice*(1-s.Config.StopLoss) {
			return true, currentCandle.Close, "StopLoss"
		}
		// Take Profit
		if currentCandle.Close >= trade.EntryPrice*(1+s.Config.TakeProfit) {
			return true, currentCandle.Close, "TakeProfit"
		}
	} else if trade.Side == "Short" {
		// Stop Loss
		if currentCandle.Close >= trade.EntryPrice*(1+s.Config.StopLoss) {
			return true, currentCandle.Close, "StopLoss"
		}
		// Take Profit
		if currentCandle.Close <= trade.EntryPrice*(1-s.Config.TakeProfit) {
			return true, currentCandle.Close, "TakeProfit"
		}
	}

	return false, 0.0, ""
}
