package reporting

import (
	"os"
	"go-backtesting/internal/model"
	"html/template"
	"time"
)

type Stats struct {
	TotalTrades        int
	WinRate            float64
	ProfitFactor       float64
	MaxDrawdown        float64
	TotalPnL           float64
	InitialCapital     float64
	FinalCapital       float64
	ROI                float64
	AvgWin             float64
	AvgLoss            float64
	WinCount           int
	LossCount          int
	LongCount          int
	ShortCount         int
	MaxConsecutiveWins int
	MaxConsecutiveLosses int
	AvgDuration        time.Duration
}

func CalculateStats(trades []*model.Trade, initialCapital float64) Stats {
	if len(trades) == 0 {
		return Stats{InitialCapital: initialCapital, FinalCapital: initialCapital}
	}

	wins := 0
	losses := 0
	longs := 0
	shorts := 0
	grossProfit := 0.0
	grossLoss := 0.0
	totalPnL := 0.0
	
	peak := 0.0
	drawdown := 0.0
	runningPnL := 0.0

	consecutiveWins := 0
	consecutiveLosses := 0
	maxConsecWins := 0
	maxConsecLosses := 0
	
	totalDuration := int64(0)

	for _, t := range trades {
		if !t.Active {
			totalPnL += t.PnL
			runningPnL += t.PnL
			
			duration := t.ExitTime - t.EntryTime
			totalDuration += duration
			
			if t.Side == "Long" { longs++ } else { shorts++ }

			if t.PnL > 0 {
				wins++
				grossProfit += t.PnL
				
				consecutiveWins++
				consecutiveLosses = 0
				if consecutiveWins > maxConsecWins {
					maxConsecWins = consecutiveWins
				}
			} else {
				losses++
				grossLoss += -t.PnL // positive value
				
				consecutiveLosses++
				consecutiveWins = 0
				if consecutiveLosses > maxConsecLosses {
					maxConsecLosses = consecutiveLosses
				}
			}
			
			// MDD
			if runningPnL > peak {
				peak = runningPnL
			}
			dd := peak - runningPnL
			if dd > drawdown {
				drawdown = dd
			}
		}
	}

	winRate := 0.0
	if len(trades) > 0 {
		winRate = (float64(wins) / float64(len(trades))) * 100.0
	}
	
	pf := 0.0
	if grossLoss > 0 {
		pf = grossProfit / grossLoss
	} else if grossProfit > 0 {
		pf = 999.0 // Infinite
	}
	
	avgWin := 0.0
	if wins > 0 {
		avgWin = grossProfit / float64(wins)
	}
	
	avgLoss := 0.0
	if losses > 0 {
		avgLoss = grossLoss / float64(losses)
	}
	
	avgDuration := time.Duration(0)
	if len(trades) > 0 {
		avgDuration = time.Duration(totalDuration / int64(len(trades))) * time.Millisecond
	}
	
	finalCapital := initialCapital + totalPnL
	roi := 0.0
	if initialCapital > 0 {
		roi = (totalPnL / initialCapital) * 100.0
	}

	return Stats{
		TotalTrades:          len(trades),
		WinRate:              winRate,
		ProfitFactor:         pf,
		MaxDrawdown:          drawdown,
		TotalPnL:             totalPnL,
		InitialCapital:       initialCapital,
		FinalCapital:         finalCapital,
		ROI:                  roi,
		AvgWin:               avgWin,
		AvgLoss:              avgLoss,
		WinCount:             wins,
		LossCount:            losses,
		LongCount:            longs,
		ShortCount:           shorts,
		MaxConsecutiveWins:   maxConsecWins,
		MaxConsecutiveLosses: maxConsecLosses,
		AvgDuration:          avgDuration,
	}
}

// GenerateHTMLChart creates a simple HTML file with TradingView Lightweight Charts
func GenerateHTMLChart(candles []model.Candle, trades []*model.Trade, filename string) error {
	// Prepare data for template
	// We need JSON strings
	
	// Simplify: just writing a huge string manually or using text/template
	// with data passed as JS objects.
	
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	tmpl := `<!DOCTYPE html>
<html>
<head>
	<title>Backtest Results</title>
	<script src="https://unpkg.com/lightweight-charts@3.8.0/dist/lightweight-charts.standalone.production.js"></script>
	<style>
		body { padding: 0; margin: 0; }
		#chart { position: absolute; width: 100%; height: 100%; }
	</style>
</head>
<body>
	<div id="chart"></div>
	<script>
		const chart = LightweightCharts.createChart(document.getElementById('chart'), {
			width: window.innerWidth,
			height: window.innerHeight,
			layout: { backgroundColor: '#ffffff', textColor: '#333' },
			grid: { vertLines: { color: '#eee' }, horzLines: { color: '#eee' } },
		});

		const candleSeries = chart.addCandlestickSeries();
		const data = [
			{{range .Candles}}
			{ time: {{.Timestamp}}/1000, open: {{.Open}}, high: {{.High}}, low: {{.Low}}, close: {{.Close}} },
			{{end}}
		];
		candleSeries.setData(data);

		const markers = [
			{{range .Trades}}
			{ time: {{.EntryTime}}/1000, position: '{{if eq .Side "Long"}}belowBar{{else}}aboveBar{{end}}', color: '{{if eq .Side "Long"}}#2196F3{{else}}#E91E63{{end}}', shape: '{{if eq .Side "Long"}}arrowUp{{else}}arrowDown{{end}}', text: '{{.Side}} {{.EntryPattern}}' },
			{ time: {{.ExitTime}}/1000, position: '{{if eq .Side "Long"}}aboveBar{{else}}belowBar{{end}}', color: '{{if gt .PnL 0.0}}#4CAF50{{else}}#F44336{{end}}', shape: 'circle', text: 'Exit {{.Reason}}' },
			{{end}}
		];
		// Sort markers by time
		markers.sort((a, b) => a.time - b.time);
		candleSeries.setMarkers(markers);
		
		// Fit content to show all data
		chart.timeScale().fitContent();
	</script>
</body>
</html>`

	t := template.Must(template.New("chart").Parse(tmpl))
	return t.Execute(f, struct {
		Candles []model.Candle
		Trades  []*model.Trade
	}{
		Candles: candles,
		Trades:  trades,
	})
}
