package main

import (
	"database/sql"
	"flag"
	"fmt"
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
)

func main() {
	flag.StringVar(&DBFile, "db", DBFile, "database file location")
	flag.StringVar(&Address, "addr", Address, "remote host address to ping")
	flag.DurationVar(&PingInterval, "ping", PingInterval, "interval between pings")
	flag.DurationVar(&ProbeInterval, "probe", ProbeInterval, "duration of each probe run")
	flag.Parse()

	db, err := openDB(DBFile)
	if err != nil {
		log.Fatal("pinger: ", err)
	}
	defer db.Close()

	ticker := time.NewTicker(ProbeInterval)
	for {
		go ping(db)
		<-ticker.C
	}
}

func ping(db *sql.DB) {
	pinger, err := probing.NewPinger(Address)
	if err != nil {
		panic(err)
	}
	pinger.Interval = PingInterval
	pinger.Timeout = ProbeInterval - time.Second
	err = pinger.Run()
	if err != nil {
		panic(err)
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
