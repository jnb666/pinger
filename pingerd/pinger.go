package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
	probing "github.com/prometheus-community/pro-bing"
	log "github.com/sirupsen/logrus"
)

var (
	DBFile        = filepath.Join(configDir(), "stats.db")
	Address       = "1.1.1.1"
	PingInterval  = time.Second
	ProbeInterval = 60 * time.Second
	Host          = "pingmon"
	Port          = 9876
	MaxRange      = 31 * 24 * time.Hour
)

// Stats is the JSON record returned by the /stats endpoint.
type Stats struct {
	Time    time.Time `json:"time"`
	PktLoss float64   `json:"pkt_loss"`
	MinRTT  float64   `json:"min_rtt"`
	MaxRTT  float64   `json:"max_rtt"`
	AvgRTT  float64   `json:"avg_rtt"`
}

func main() {
	flag.StringVar(&DBFile, "db", DBFile, "database file location")
	flag.StringVar(&Address, "addr", Address, "remote host address to ping")
	flag.DurationVar(&PingInterval, "ping", PingInterval, "interval between pings")
	flag.DurationVar(&ProbeInterval, "probe", ProbeInterval, "duration of each probe run")
	flag.StringVar(&Host, "host", Host, "host name or address for web service to listen on (empty for all interfaces)")
	flag.IntVar(&Port, "port", Port, "port for web service to listen on")
	flag.Parse()

	db, err := openDB(DBFile)
	if err != nil {
		log.Fatal("pinger: ", err)
	}
	defer db.Close()

	go serve(db, net.JoinHostPort(Host, fmt.Sprint(Port)))

	ticker := time.NewTicker(ProbeInterval)
	for {
		go ping(db)
		<-ticker.C
	}
}

func ping(db *sql.DB) {
	pinger, err := probing.NewPinger(Address)
	if err != nil {
		log.Error("pinger: ", err)
		return
	}
	pinger.Interval = PingInterval
	pinger.Timeout = ProbeInterval - time.Second
	err = pinger.Run()
	if err != nil {
		log.Error("pinger: ", err)
		return
	}
	stats := pinger.Statistics()
	log.Infof("pinger: %.4g%% packet loss, %s/%s/%s min/max/avg RTT",
		stats.PacketLoss, round(stats.MinRtt), round(stats.MaxRtt), round(stats.AvgRtt))
	_, err = db.Exec(
		`INSERT INTO stats (time, pkt_loss, min_rtt, max_rtt, avg_rtt) VALUES (?, ?, ?, ?, ?)`,
		time.Now(), stats.PacketLoss, msec(stats.MinRtt), msec(stats.MaxRtt), msec(stats.AvgRtt),
	)
	if err != nil {
		log.Error("pinger: ", err)
	}
}

// serve runs the web service: GET /stats?start=<RFC3339>&end=<RFC3339> returns a JSON array of Stats.
func serve(db *sql.DB, addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		start, err := time.Parse(time.RFC3339, r.FormValue("start"))
		if err != nil {
			http.Error(w, "invalid start time: "+err.Error(), http.StatusBadRequest)
			return
		}
		end, err := time.Parse(time.RFC3339, r.FormValue("end"))
		if err != nil {
			http.Error(w, "invalid end time: "+err.Error(), http.StatusBadRequest)
			return
		}
		if end.Before(start) || end.Sub(start) > MaxRange {
			http.Error(w, "invalid time range", http.StatusBadRequest)
			return
		}
		stats, err := getStats(db, start, end)
		if err != nil {
			log.Error("pinger: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log.Debugf("pinger: %s %s returned %d records", r.RemoteAddr, r.URL, len(stats))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	})
	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	log.Info("pinger: Web service listening on http://", addr)
	log.Fatal("pinger: ", srv.ListenAndServe())
}

func getStats(db *sql.DB, start, end time.Time) ([]Stats, error) {
	rows, err := db.Query(
		`SELECT time, pkt_loss, min_rtt, max_rtt, avg_rtt FROM stats
			WHERE datetime(time) >= ? AND datetime(time) <= ? ORDER BY time`,
		start.UTC().Format(time.DateTime),
		end.UTC().Format(time.DateTime),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats := []Stats{}
	for rows.Next() {
		var s Stats
		if err = rows.Scan(&s.Time, &s.PktLoss, &s.MinRTT, &s.MaxRTT, &s.AvgRTT); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

func openDB(file string) (*sql.DB, error) {
	log.Info("pinger: Writing stats database to ", file)
	db, err := sql.Open("sqlite3", file)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	err = db.Ping()
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS stats (
	time TIMESTAMP PRIMARY KEY,
	pkt_loss FLOAT NOT NULL,
	min_rtt FLOAT NOT NULL,
	max_rtt FLOAT NOT NULL,
	avg_rtt FLOAT NOT NULL
);
`)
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

func msec(d time.Duration) float64 {
	return d.Seconds() * 1000
}

func round(d time.Duration) string {
	return fmt.Sprintf("%.1fms", d.Seconds()*1000)
}
