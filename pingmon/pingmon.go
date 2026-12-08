package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/jnb666/pinger/gui"
	log "github.com/sirupsen/logrus"
)

const (
	WindowWidth  = 800
	WindowHeight = 480
	FontSize     = 12
	TitleSize    = 16
	HBorder      = 40
	VBorder      = 30
	PlotHeight   = WindowHeight - 2*VBorder
	PlotWidth    = WindowWidth - 2*HBorder
	BarSize      = 0.5
	BarDuration  = time.Minute
	MaxDuration  = 24 * time.Hour
	MaxRTT       = 250.0
	TickSize     = 4
	PollInterval = time.Minute
	HTTPTimeout  = 5 * time.Second
)

var (
	Black    = rgb(0)
	DarkGray = rgb(0x202020)
	White    = rgb(0xffffff)
	Yellow   = rgb(0xc8c800)
	Blue     = rgb(0x0000ff)
	Green    = rgb(0x00c800)
	Red      = rgb(0xff0000)
)

// Stats is the JSON record returned by the pingerd /stats endpoint.
type Stats struct {
	Time    time.Time `json:"time"`
	PktLoss float64   `json:"pkt_loss"`
	MinRTT  float64   `json:"min_rtt"`
	MaxRTT  float64   `json:"max_rtt"`
	AvgRTT  float64   `json:"avg_rtt"`
}

// Client fetches stats from the pingerd web service.
type Client struct {
	baseURL string
	http    *http.Client
}

func main() {
	host := flag.String("host", "pingmon", "pingerd web service host name or address")
	port := flag.Int("port", 9876, "pingerd web service port")
	verbose := flag.Bool("v", false, "enable verbose logging")
	flag.Parse()
	if *verbose {
		log.SetLevel(log.DebugLevel)
	}
	client := &Client{
		baseURL: "http://" + net.JoinHostPort(*host, fmt.Sprint(*port)),
		http:    &http.Client{Timeout: HTTPTimeout},
	}
	log.Info("Using pingerd web service at ", client.baseURL)

	g, err := gui.New("pingmon", WindowWidth, WindowHeight)
	if err != nil {
		panic(err)
	}
	defer g.Destroy()

	pollLatest := true
	start := time.Now().Add(-MaxDuration)
	var lastPoll time.Time
	var stats []Stats

	g.OnKey(sdl.K_LEFT, func() {
		var from time.Time
		if pollLatest {
			pollLatest = false
			t := time.Now().Local().AddDate(0, 0, -1)
			from = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
		} else {
			from = start.AddDate(0, 0, -1)
		}
		stats, start = updateStats(client, stats, start, from)
	})

	g.OnKey(sdl.K_RIGHT, func() {
		if !pollLatest {
			from := start.AddDate(0, 0, 1)
			if time.Since(from) < MaxDuration {
				pollLatest = true
				from = time.Now().Add(-MaxDuration)
			}
			stats, start = updateStats(client, stats, start, from)
		}
	})

	for g.PollEvents() {
		if pollLatest && time.Since(lastPoll) > PollInterval {
			stats, start = updateStats(client, stats, start, time.Now().Add(-MaxDuration))
			lastPoll = time.Now()
		}
		g.SetColor(Black)
		g.Clear()
		draw(g, stats, start)
		g.Present()
	}
}

func updateStats(c *Client, prevStats []Stats, prevStart, start time.Time) ([]Stats, time.Time) {
	stats, err := c.getStats(start)
	if err != nil {
		// server may be temporarily unavailable - keep showing previous data and retry on next poll
		log.Error(err)
		return prevStats, prevStart
	}
	if len(stats) == 0 {
		return prevStats, prevStart
	}
	return stats, start
}

func (c *Client) getStats(start time.Time) ([]Stats, error) {
	log.Debug("get stats since ", start.Format(time.DateTime))
	query := url.Values{
		"start": {start.Format(time.RFC3339)},
		"end":   {start.Add(MaxDuration).Format(time.RFC3339)},
	}
	resp, err := c.http.Get(c.baseURL + "/stats?" + query.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("get stats: %s: %s", resp.Status, msg)
	}
	var stats []Stats
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return nil, fmt.Errorf("get stats: %w", err)
	}
	for _, s := range stats {
		log.Debugf("%s loss=%.0f%% rtt=%.1f/%.1f/%.1fms",
			s.Time.Local().Format(time.TimeOnly), s.PktLoss, s.MinRTT, s.MaxRTT, s.AvgRTT)
	}
	return stats, nil
}

func draw(g *gui.GUI, stats []Stats, start time.Time) {
	// graph background
	g.SetColor(DarkGray)
	g.FillRect(HBorder, VBorder, PlotWidth, PlotHeight)
	g.SetColor(White)
	g.DrawRect(HBorder-1, VBorder-1, PlotWidth+3, PlotHeight+2)
	// title
	g.SetFont(TitleSize)
	if start.Hour() == 0 && start.Minute() == 0 {
		g.DrawText(WindowWidth/2, 4, gui.AlignCenter, "Ping stats for %s", start.Format("Mon 2 Jan"))
	} else {
		g.DrawText(WindowWidth/2, 4, gui.AlignCenter, "Ping stats since %s", start.Format("Mon 2 Jan 3pm"))
	}
	// left scale
	g.SetFont(FontSize)
	g.DrawText(4, 4, gui.AlignLeft, "Loss %%")
	for f := float32(0); f <= 1.001; f += 0.2 {
		y := VBorder + PlotHeight*f - 1
		g.DrawLine(HBorder-TickSize-1, y, HBorder-1, y)
		g.DrawText(HBorder-TickSize-2, y-FontSize/2, gui.AlignRight, "%.0f%%", 100*f)
	}
	// right scale
	g.DrawText(WindowWidth-4, 4, gui.AlignRight, "RTT ms")
	for f := float32(0); f <= 1.001; f += 0.1 {
		y := VBorder + PlotHeight*(1-f)
		g.DrawLine(HBorder+PlotWidth+1, y, HBorder+PlotWidth+TickSize, y)
		g.DrawText(HBorder+PlotWidth+TickSize+3, y-FontSize/2, gui.AlignLeft, "%.0f", f*MaxRTT)
	}
	// time axis
	t := start.Add(MaxDuration)
	lastHour := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, time.Local)
	tick := t.Sub(lastHour)
	for tick <= MaxDuration {
		x := HBorder + PlotWidth*(1-float32(tick)/float32(MaxDuration))
		g.DrawLine(x, VBorder+PlotHeight, x, VBorder+PlotHeight+TickSize)
		g.DrawText(x, VBorder+PlotHeight+TickSize+2, gui.AlignCenter, "%s", t.Add(-tick).Format("3pm"))
		tick += MaxDuration / 12
	}
	// draw max,avg,min rtt ascending from base
	g.SetColor(Yellow)
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.MaxRTT / MaxRTT })
	g.SetColor(Blue)
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.AvgRTT / MaxRTT })
	g.SetColor(Green)
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.MinRTT / MaxRTT })
	// draw packet loss descending from top
	g.SetColor(Red)
	drawBars(g, stats, start, true, func(s Stats) float64 { return s.PktLoss / 100 })
}

func drawBars(g *gui.GUI, stats []Stats, start time.Time, fromTop bool, value func(s Stats) float64) {
	w := float32(max(BarSize, 1))
	for _, s := range stats {
		x := HBorder + BarSize*float32(s.Time.Sub(start))/float32(BarDuration)
		h := PlotHeight * float32(min(value(s), 1))
		if fromTop {
			g.FillRect(x, VBorder, w, h)
		} else {
			g.FillRect(x, VBorder+PlotHeight-h, w, h)
		}
	}
}

func rgb(col uint32) color.RGBA {
	return color.RGBA{R: uint8(col >> 16), G: uint8(col >> 8), B: uint8(col), A: 255}
}
