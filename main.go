package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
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
	// do not return the server struct in a response because it contains the rcon pass
	Server struct {
		Uuid     string
		Name     string
		RconUrl  string
		RconPort string
		RconPass string
	}

	Config struct {
		BaseUrl    string
		ApiKey     string
		Servers    map[string]Server
		TailLength string
		Auth       struct {
			Username string
			Password string
		}
	}
)

// Prometheus collector

type asaCollector struct {
	client       *APIClient
	dockerClient *DockerClient
	config       Config
	up           *prometheus.Desc
	//uptimeSeconds *prometheus.Desc
	players     *prometheus.Desc
	peakPlayers *prometheus.Desc
	playerHours *prometheus.Desc
	crashed     *prometheus.Desc
	// below will need to be scraped from logs and not just ServerMetrics
	fps     *prometheus.Desc
	gtMs    *prometheus.Desc
	gtMaxMs *prometheus.Desc
	// these seem to always be -1?
	//gtCpuMs          *prometheus.Desc
	//offCpuPct        *prometheus.Desc
	boxIdlePct     *prometheus.Desc
	procCores      *prometheus.Desc
	otherCores     *prometheus.Desc
	conns          *prometheus.Desc
	npcActive      *prometheus.Desc
	npcActiveTamed *prometheus.Desc
	npc            *prometheus.Desc
	structures     *prometheus.Desc
	hitches        *prometheus.Desc
	gc             *prometheus.Desc
	gcMs           *prometheus.Desc
	// save ms seems to not be used
	hardFaultsPerSec *prometheus.Desc
	outKBps          *prometheus.Desc
	// pelican server resources
	memoryBytes      *prometheus.Desc
	cpuAbsolute      *prometheus.Desc
	diskBytes        *prometheus.Desc
	networkRxBytes   *prometheus.Desc
	networkTxBytes   *prometheus.Desc
	diskIoReadBytes  *prometheus.Desc
	diskIoWriteBytes *prometheus.Desc
	// use the pelican uptime vs the ServerMetrics file uptime
	uptimeSeconds *prometheus.Desc
}

func NewAsaCollector(config Config) *asaCollector {
	return &asaCollector{
		client:       NewAPIClient(config.BaseUrl, config.ApiKey, &http.Client{Timeout: time.Minute}),
		dockerClient: NewDockerClient(config.TailLength),
		config:       config,
		// ServerMetrics file
		up: prometheus.NewDesc(
			"pelican_asa_up",
			"Whether or not a server is up",
			[]string{"server_name", "server_uuid"}, nil,
		),
		players: prometheus.NewDesc(
			"pelican_asa_players",
			"The current online player count",
			[]string{"server_name", "server_uuid"}, nil,
		),
		peakPlayers: prometheus.NewDesc(
			"pelican_asa_peak_players_total",
			"The peak number of online players",
			[]string{"server_name", "server_uuid"}, nil,
		),
		playerHours: prometheus.NewDesc(
			"pelican_asa_player_hours_seconds_total",
			"The player hours count in seconds",
			[]string{"server_name", "server_uuid"}, nil,
		),
		crashed: prometheus.NewDesc(
			"pelican_asa_crashed_total",
			"The crashed players (?) count",
			[]string{"server_name", "server_uuid"}, nil,
		),
		// ServerPerf line
		fps: prometheus.NewDesc(
			"pelican_asa_fps",
			"The server FPS",
			[]string{"server_name", "server_uuid"}, nil,
		),
		gtMs: prometheus.NewDesc(
			"pelican_asa_game_thread_milliseconds",
			"average frame processing time in seconds",
			[]string{"server_name", "server_uuid"}, nil,
		),
		gtMaxMs: prometheus.NewDesc(
			"pelican_asa_game_thread_max_milliseconds",
			"peak frame processing time in seconds",
			[]string{"server_name", "server_uuid"}, nil,
		),
		boxIdlePct: prometheus.NewDesc(
			"pelican_asa_box_idle_percent",
			"percent idle of the host machine",
			[]string{"server_name", "server_uuid"}, nil,
		),
		procCores: prometheus.NewDesc(
			"pelican_asa_active_cores_percent",
			"percent of cores being used for primary thread/application",
			[]string{"server_name", "server_uuid"}, nil,
		),
		otherCores: prometheus.NewDesc(
			"pelican_asa_other_cores_percent",
			"percent of cores being used for other purposes",
			[]string{"server_name", "server_uuid"}, nil,
		),
		conns: prometheus.NewDesc(
			"pelican_asa_connections",
			"current connections to server",
			[]string{"server_name", "server_uuid"}, nil,
		),
		npcActive: prometheus.NewDesc(
			"pelican_asa_active_npc_count",
			"currently active npcs",
			[]string{"server_name", "server_uuid"}, nil,
		),
		npcActiveTamed: prometheus.NewDesc(
			"pelican_asa_active_tamed_npc_count",
			"currently active tamed npcs",
			[]string{"server_name", "server_uuid"}, nil,
		),
		npc: prometheus.NewDesc(
			"pelican_asa_npc_count",
			"count of all npcs at this tick",
			[]string{"server_name", "server_uuid"}, nil,
		),
		structures: prometheus.NewDesc(
			"pelican_asa_structures_count",
			"count of all structures at this tick",
			[]string{"server_name", "server_uuid"}, nil,
		),
		hitches: prometheus.NewDesc(
			"pelican_asa_hitches_total",
			"log line structures",
			[]string{"server_name", "server_uuid"}, nil,
		),
		gc: prometheus.NewDesc(
			"pelican_asa_gc_ran",
			"whether or not garbage collection was run this tick",
			[]string{"server_name", "server_uuid"}, nil,
		),
		gcMs: prometheus.NewDesc(
			"pelican_asa_gc_milliseconds",
			"time spent collecting garbage this tick",
			[]string{"server_name", "server_uuid"}, nil,
		),
		hardFaultsPerSec: prometheus.NewDesc(
			"pelican_asa_hard_faults",
			"average (?) hard faults per second, is related to paging issues",
			[]string{"server_name", "server_uuid"}, nil,
		),
		outKBps: prometheus.NewDesc(
			"pelican_asa_network_out_kilobytes",
			"current network out in kilobytes",
			[]string{"server_name", "server_uuid"}, nil,
		),
		// Pelican Get Resources API metrics
		memoryBytes: prometheus.NewDesc(
			"pelican_asa_memory_bytes",
			"The server memory consumption in bytes",
			[]string{"server_name", "server_uuid"}, nil,
		),
		cpuAbsolute: prometheus.NewDesc(
			"pelican_asa_cpu_percent",
			"The CPU consumption of the server",
			[]string{"server_name", "server_uuid"}, nil,
		),
		diskBytes: prometheus.NewDesc(
			"pelican_asa_disk_bytes",
			"The bytes stored on disk for the server",
			[]string{"server_name", "server_uuid"}, nil,
		),
		networkRxBytes: prometheus.NewDesc(
			"pelican_asa_network_receive_bytes_total",
			"The total incoming bytes",
			[]string{"server_name", "server_uuid"}, nil,
		),
		networkTxBytes: prometheus.NewDesc(
			"pelican_asa_network_transmit_bytes_total",
			"The total outgoing bytes",
			[]string{"server_name", "server_uuid"}, nil,
		),
		diskIoReadBytes: prometheus.NewDesc(
			"pelican_asa_disk_read_bytes_total",
			"The total bytes read from disk",
			[]string{"server_name", "server_uuid"}, nil,
		),
		diskIoWriteBytes: prometheus.NewDesc(
			"pelican_asa_disk_write_bytes_total",
			"The total bytes written to disk",
			[]string{"server_name", "server_uuid"}, nil,
		),
		uptimeSeconds: prometheus.NewDesc(
			"pelican_asa_uptime_seconds",
			"The server uptime in seconds",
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
	ch <- collector.fps
	ch <- collector.gtMs
	ch <- collector.gtMaxMs
	ch <- collector.boxIdlePct
	ch <- collector.procCores
	ch <- collector.otherCores
	ch <- collector.conns
	ch <- collector.npcActive
	ch <- collector.npcActiveTamed
	ch <- collector.npc
	ch <- collector.structures
	ch <- collector.hitches
	ch <- collector.gc
	ch <- collector.gcMs
	ch <- collector.hardFaultsPerSec
	ch <- collector.outKBps
	ch <- collector.memoryBytes
	ch <- collector.cpuAbsolute
	ch <- collector.diskBytes
	ch <- collector.networkRxBytes
	ch <- collector.networkTxBytes
	ch <- collector.diskIoReadBytes
	ch <- collector.diskIoWriteBytes
}

// runs when /metrics is queried and spits out the current values
// as the guy on stackoverflow said, "I have no idea how this works, but it does"
func (collector *asaCollector) Collect(ch chan<- prometheus.Metric) {

	for _, server := range collector.config.Servers {
		// check if server is up with docker client

		is_up, err := collector.dockerClient.IsUp(server.Uuid)
		if err != nil {
			// panic to avoid crashing entirely
			log.Warn(err)
		}
		if !is_up {
			// recognize server is down
			log.Info(server.Uuid + " is DOWN")
			ch <- prometheus.MustNewConstMetric(collector.up, prometheus.CounterValue, 0, server.Name, server.Uuid)
		} else {
			// recognize server is up
			log.Info(server.Uuid + " is UP")
			ch <- prometheus.MustNewConstMetric(collector.up, prometheus.CounterValue, 1, server.Name, server.Uuid)
			// Docker Log collection
			line, err := collector.dockerClient.FindLog(server.Uuid, "ServerPerf")
			if err != nil {
				log.Warn(err)
			}
			// horrible but it works
			pattern := `^(?P<header>.+:)(?:\s.?)fps=(?P<fps>-?\d+\Q.\E?\d*)(?:.*)gtMs=(?P<gtMs>-?\d+\Q.\E?\d*)(?:.*)gtMaxMs=(?P<gtMaxMs>-?\d+\Q.\E?\d*)(?:.*)gtCpuMs=(?P<gtCpuMs>-?\d+\Q.\E?\d*)(?:.*)offCpuPct=(?P<offCpuPct>-?\d+\Q.\E?\d*)(?:.*)boxIdlePct=(?P<boxIdlePct>-?\d+\Q.\E?\d*)(?:.*)procCores=(?P<procCores>-?\d+\Q.\E?\d*)(?:.*)otherCores=(?P<otherCores>-?\d+\Q.\E?\d*)(?:.*)conns=(?P<conns>-?\d+\Q.\E?\d*)(?:.*)npcActive=(?P<npcActive>-?\d+\Q.\E?\d*)(?:.*)npcActiveTamed=(?P<npcActiveTamed>-?\d+\Q.\E?\d*)(?:.*)npc=(?P<npc>-?\d+\Q.\E?\d*)(?:.*)structures=(?P<structures>-?\d+\Q.\E?\d*)(?:.*)hitches=(?P<hitches>-?\d+\Q.\E?\d*)(?:.*)gc=(?P<gc>-?\d+\Q.\E?\d*)(?:.*)gcMs=(?P<gcMs>-?\d+\Q.\E?\d*)(?:.*)saveMs=(?P<saveMs>-?\d+\Q.\E?\d*)(?:.*)hardFaultsPerSec=(?P<hardFaultsPerSec>-?\d+\Q.\E?\d*)(?:.*)outKBps=(?P<outKBps>-?\d+\Q.\E?\d*)(?:.*)$`
			re := regexp.MustCompile(pattern)
			match := re.FindStringSubmatch(line)
			if match == nil {
				log.Warn("Log line not found")
			} else {
				// make array/map/whatever it is in golang with the named results
				for i, name := range re.SubexpNames() {
					if name != "" {
						val, err := strconv.ParseFloat(match[i], 64)
						if err == nil {
							switch name {
							case "fps":
								ch <- prometheus.MustNewConstMetric(collector.fps, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "gtMs":
								ch <- prometheus.MustNewConstMetric(collector.gtMs, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "gtMaxMs":
								ch <- prometheus.MustNewConstMetric(collector.gtMaxMs, prometheus.CounterValue, val, server.Name, server.Uuid)
							case "boxIdlePct":
								ch <- prometheus.MustNewConstMetric(collector.boxIdlePct, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "procCores":
								ch <- prometheus.MustNewConstMetric(collector.procCores, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "otherCores":
								ch <- prometheus.MustNewConstMetric(collector.otherCores, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "conns":
								ch <- prometheus.MustNewConstMetric(collector.conns, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "npcActive":
								ch <- prometheus.MustNewConstMetric(collector.npcActive, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "npcActiveTamed":
								ch <- prometheus.MustNewConstMetric(collector.npcActiveTamed, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "structures":
								ch <- prometheus.MustNewConstMetric(collector.structures, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "hitches":
								ch <- prometheus.MustNewConstMetric(collector.hitches, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "gc":
								ch <- prometheus.MustNewConstMetric(collector.gc, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "gcMs":
								ch <- prometheus.MustNewConstMetric(collector.gcMs, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "hardFaultsPerSec":
								ch <- prometheus.MustNewConstMetric(collector.hardFaultsPerSec, prometheus.GaugeValue, val, server.Name, server.Uuid)
							case "outKBps":
								ch <- prometheus.MustNewConstMetric(collector.outKBps, prometheus.GaugeValue, val, server.Name, server.Uuid)
							}
						}
					}
				}
			}
			// Pelican API resources collection
			resourcesresponse, err := collector.client.GetResources(server.Uuid)
			if err != nil {
				log.Warn(err)
			} else {
				ch <- prometheus.MustNewConstMetric(collector.uptimeSeconds, prometheus.CounterValue, float64(resourcesresponse.Attributes.Resources.Uptime), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.memoryBytes, prometheus.GaugeValue, float64(resourcesresponse.Attributes.Resources.MemoryBytes), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.cpuAbsolute, prometheus.GaugeValue, float64(resourcesresponse.Attributes.Resources.CpuAbsolute), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.diskBytes, prometheus.GaugeValue, float64(resourcesresponse.Attributes.Resources.DiskBytes), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.networkRxBytes, prometheus.CounterValue, float64(resourcesresponse.Attributes.Resources.NetworkRxBytes), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.networkTxBytes, prometheus.CounterValue, float64(resourcesresponse.Attributes.Resources.NetworkTxBytes), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.diskIoReadBytes, prometheus.CounterValue, float64(resourcesresponse.Attributes.Resources.DiskIoReadBytes), server.Name, server.Uuid)
				ch <- prometheus.MustNewConstMetric(collector.diskIoWriteBytes, prometheus.CounterValue, float64(resourcesresponse.Attributes.Resources.DiskIoWriteBytes), server.Name, server.Uuid)
			}
			// ServerMetrics file collection
			listresponse, err := collector.client.ListFiles(server.Uuid, "ShooterGame/Saved/ServerMetrics")
			if err != nil {
				log.Warn(err)
			}
			for _, file := range listresponse.Data {
				fileresponse, err := collector.client.ReadFile(server.Uuid, "ShooterGame/Saved/ServerMetrics/"+file.Attributes.Name)
				if err != nil {
					log.Warn(err)
				}

				for _, line := range strings.Split(string(fileresponse.content), "\n") {
					metric := strings.Split(line, "=")
					if len(metric) == 2 {
						value, err := strconv.ParseFloat(metric[1], 64)
						if err == nil {
							switch metric[0] {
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
	http.HandleFunc("/api/listplayers", config.listPlayers)

	log.Info("Beginning to serve on port :" + strconv.Itoa(*port))
	log.Fatal(http.ListenAndServe(":"+strconv.Itoa(*port), nil))
}
