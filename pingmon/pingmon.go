package main

import (
	"database/sql"
	"flag"
	"image/color"
	"os"
	"path/filepath"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/jnb666/pinger/gui"
	_ "github.com/mattn/go-sqlite3"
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
	PollDB       = time.Minute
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

type Stats struct {
	time    time.Time
	pktLoss float64
	minRTT  float64
	maxRTT  float64
	avgRTT  float64
}

func main() {
	dbFile := filepath.Join(configDir(), "stats.db")
	flag.StringVar(&dbFile, "db", dbFile, "database file location")
	verbose := flag.Bool("v", false, "enable verbose logging")
	flag.Parse()
	if flag.NArg() > 0 {
		dbFile = flag.Arg(0)
	}
	if *verbose {
		log.SetLevel(log.DebugLevel)
	}
	db, err := openDB(dbFile)
	if err != nil {
		panic(err)
	}
	defer db.Close()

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
		stats, start = updateStats(db, stats, start, from)
	})

	g.OnKey(sdl.K_RIGHT, func() {
		if !pollLatest {
			from := start.AddDate(0, 0, 1)
			if time.Since(from) < MaxDuration {
				pollLatest = true
				from = time.Now().Add(-MaxDuration)
			}
			stats, start = updateStats(db, stats, start, from)
		}
	})

	for g.PollEvents() {
		if pollLatest && time.Since(lastPoll) > PollDB {
			stats, start = updateStats(db, stats, start, time.Now().Add(-MaxDuration))
			lastPoll = time.Now()
		}
		g.SetColor(Black)
		g.Clear()
		draw(g, stats, start)
		g.Present()
	}
}

func updateStats(db *sql.DB, prevStats []Stats, prevStart, start time.Time) ([]Stats, time.Time) {
	stats, err := getStats(db, start)
	if err != nil {
		log.Fatal(err)
	}
	if len(stats) == 0 {
		return prevStats, prevStart
	}
	return stats, start
}

func getStats(db *sql.DB, start time.Time) (stats []Stats, err error) {
	log.Debug("get stats since ", start.Format(time.DateTime))
	rows, err := db.Query(
		`SELECT time, pkt_loss, min_rtt, max_rtt, avg_rtt FROM stats 
			WHERE datetime(time) >= ? AND datetime(time) <= ?`,
		start.In(time.UTC).Format(time.DateTime),
		start.Add(MaxDuration).In(time.UTC).Format(time.DateTime),
	)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s Stats
		if err = rows.Scan(&s.time, &s.pktLoss, &s.minRTT, &s.maxRTT, &s.avgRTT); err != nil {
			return nil, err
		}
		log.Debugf("%s loss=%.0f%% rtt=%.1f/%.1f/%.1fms\n",
			s.time.Format(time.TimeOnly), s.pktLoss, s.minRTT, s.maxRTT, s.avgRTT)
		stats = append(stats, s)
	}
	return stats, rows.Err()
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
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.maxRTT / MaxRTT })
	g.SetColor(Blue)
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.avgRTT / MaxRTT })
	g.SetColor(Green)
	drawBars(g, stats, start, false, func(s Stats) float64 { return s.minRTT / MaxRTT })
	// draw packet loss descending from top
	g.SetColor(Red)
	drawBars(g, stats, start, true, func(s Stats) float64 { return s.pktLoss / 100 })
}

func drawBars(g *gui.GUI, stats []Stats, start time.Time, fromTop bool, value func(s Stats) float64) {
	w := float32(max(BarSize, 1))
	for _, s := range stats {
		x := HBorder + BarSize*float32(s.time.Sub(start))/float32(BarDuration)
		h := PlotHeight * float32(min(value(s), 1))
		if fromTop {
			g.FillRect(x, VBorder, w, h)
		} else {
			g.FillRect(x, VBorder+PlotHeight-h, w, h)
		}
	}
}

func openDB(dbFile string) (*sql.DB, error) {
	log.Info("Open database: ", dbFile)
	db, err := sql.Open("sqlite3", dbFile)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	err = db.Ping()
	if err != nil {
		return nil, err
	}
	return db, err
}

func configDir() string {
	var err error
	dir := filepath.Join(os.Getenv("HOME"), ".config", "pinger")
	if _, err = os.Stat(dir); os.IsNotExist(err) {
		err = os.MkdirAll(dir, 0755)
	}
	if err != nil {
		panic(err)
	}
	return dir
}

func rgb(col uint32) color.RGBA {
	return color.RGBA{R: uint8(col >> 16), G: uint8(col >> 8), B: uint8(col), A: 255}
}
