package main

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"
)

type asaCollector struct {
	uptimeSeconds *prometheus.Desc
	players       *prometheus.Desc
	peakPlayers   *prometheus.Desc
	playerHours   *prometheus.Desc
	crashed       *prometheus.Desc
	// below will need to be scraped from logs and not just ServerMetrics
	//npcActive
	//npcActiveTamed
	//npc
	//structures
	//fps
}

func NewAsaCollector() *asaCollector {
	return &asaCollector{
		uptimeSeconds: prometheus.NewDesc(
			"pelican_asa_uptime_seconds",
			"The server uptime in seconds",
			nil, nil,
		),
		players: prometheus.NewDesc(
			"pelican_asa_players",
			"The current online player count",
			nil, nil,
		),
		peakPlayers: prometheus.NewDesc(
			"pelican_asa_peak_players",
			"The peak number of online players",
			nil, nil,
		),
		playerHours: prometheus.NewDesc(
			"pelican_asa_player_hours",
			"The player hours count",
			nil, nil,
		),
		crashed: prometheus.NewDesc(
			"pelican_asa_crashed",
			"The crashed count",
			nil, nil,
		),
	}
}

// one line for each above collector
func (collector *asaCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- collector.uptimeSeconds
	ch <- collector.players
	ch <- collector.peakPlayers
	ch <- collector.playerHours
	ch <- collector.crashed
}

// runs when /metrics is queried and spits out the current values
// as the guy on stackoverflow said, "I have no idea how this works, but it does"
func (collector *asaCollector) Collect(ch chan<- prometheus.Metric) {

	//var setSystemTime float64=
	//setSystemTime = float64(time.Now().Unix())
	//ch <- prometheus.MustNewConstMetric(collector.systemTime, prometheus.GaugeValue, setSystemTime)
}

func main() {
	http.Handle("/metrics", promhttp.Handler())
	log.Info("Beginning to serve on port :69696")
	log.Fatal(http.ListenAndServe(":69696", nil))
}
