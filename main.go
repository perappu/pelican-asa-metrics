package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"
)

// Pelican API client
type (
	Server struct {
		Uuid string
		Name string
	}

	Config struct {
		BaseUrl string
		ApiKey  string
		Servers map[string]Server
	}
)

// Prometheus collector

type asaCollector struct {
	client        *Client
	config        Config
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

func NewAsaCollector(config Config) *asaCollector {
	return &asaCollector{
		client: NewClient(config.BaseUrl, config.ApiKey, &http.Client{Timeout: time.Minute}),
		config: config,
		uptimeSeconds: prometheus.NewDesc(
			"pelican_asa_uptime_seconds",
			"The server uptime in seconds",
			[]string{"server_name", "server_uuid"}, nil,
		),
		players: prometheus.NewDesc(
			"pelican_asa_players",
			"The current online player count",
			[]string{"server_name", "server_uuid"}, nil,
		),
		peakPlayers: prometheus.NewDesc(
			"pelican_asa_peak_players",
			"The peak number of online players",
			[]string{"server_name", "server_uuid"}, nil,
		),
		playerHours: prometheus.NewDesc(
			"pelican_asa_player_hours",
			"The player hours count",
			[]string{"server_name", "server_uuid"}, nil,
		),
		crashed: prometheus.NewDesc(
			"pelican_asa_crashed",
			"The crashed count",
			[]string{"server_name", "server_uuid"}, nil,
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

	for _, server := range collector.config.Servers {
		log.Info(server.Uuid)
		listresponse, err := collector.client.ListFiles(server.Uuid, "ShooterGame/Saved/ServerMetrics")
		if err != nil {
			log.Fatal(err)
		}
		for _, file := range listresponse.Data {
			fileresponse, err := collector.client.ReadFile(server.Uuid, "ShooterGame/Saved/ServerMetrics/"+file.Attributes.Name)
			if err != nil {
				log.Fatal(err)
			}

			for _, line := range strings.Split(string(fileresponse.content), "\n") {
				metric := strings.Split(line, "=")
				if len(metric) == 2 {
					value, err := strconv.ParseFloat(metric[1], 64)
					if err == nil {
						switch metric[0] {
						case "UptimeSeconds":
							ch <- prometheus.MustNewConstMetric(collector.uptimeSeconds, prometheus.CounterValue, value, server.Name, server.Uuid)
						case "Players":
							ch <- prometheus.MustNewConstMetric(collector.players, prometheus.GaugeValue, value, server.Name, server.Uuid)
						case "PeakPlayers":
							ch <- prometheus.MustNewConstMetric(collector.peakPlayers, prometheus.CounterValue, value, server.Name, server.Uuid)
						case "PlayerHours":
							ch <- prometheus.MustNewConstMetric(collector.playerHours, prometheus.CounterValue, value, server.Name, server.Uuid)
						case "Crashed":
							ch <- prometheus.MustNewConstMetric(collector.crashed, prometheus.CounterValue, value, server.Name, server.Uuid)
						}
					}
				}
			}
		}
	}
}

func main() {
	config_file := flag.String("config", "/etc/prometheus-asa-metrics/config.toml", "config file")
	port := flag.Int("port", 6969, "port")

	flag.Parse()

	var config Config
	_, err := toml.DecodeFile(*config_file, &config)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(NewAsaCollector(config))

	http.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	log.Info("Beginning to serve on port :" + strconv.Itoa(*port))
	log.Fatal(http.ListenAndServe(":"+strconv.Itoa(*port), nil))
}
