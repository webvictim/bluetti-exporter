package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var topicRe = regexp.MustCompile(`^bluetti/state/([^-]+)-(\d+)/(.+)$`)

type integrator struct {
	mu        sync.Mutex
	lastTime  time.Time
	lastValue float64
	total     float64
	hasValue  bool
}

func (i *integrator) add(value float64) float64 {
	i.mu.Lock()
	defer i.mu.Unlock()

	now := time.Now()
	if i.hasValue {
		dt := now.Sub(i.lastTime).Seconds()
		if dt < 120 {
			i.total += 0.5 * dt / 3600.0 * (i.lastValue + value)
		}
	}
	i.lastTime = now
	i.lastValue = value
	i.hasValue = true
	return i.total
}

type metrics struct {
	solarPower      *prometheus.GaugeVec
	solarPowerWh    *prometheus.GaugeVec
	gridPower       *prometheus.GaugeVec
	gridPowerWh     *prometheus.GaugeVec
	acOutputPower   *prometheus.GaugeVec
	acOutputPowerWh *prometheus.GaugeVec
	dcOutputPower   *prometheus.GaugeVec
	dcOutputPowerWh *prometheus.GaugeVec
	batteryPercent  *prometheus.GaugeVec
	acOutputOn      *prometheus.GaugeVec
	dcOutputOn      *prometheus.GaugeVec
	acInputVoltage  *prometheus.GaugeVec
	acInputFreq     *prometheus.GaugeVec
	acOutputVoltage *prometheus.GaugeVec
	acOutputFreq    *prometheus.GaugeVec

	mu          sync.Mutex
	integrators map[string]*integrator
}

func newMetrics() *metrics {
	labels := []string{"device_type", "serial_number"}

	m := &metrics{
		integrators: make(map[string]*integrator),

		solarPower: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_solar_power_watts",
			Help: "Current solar/DC input power in watts",
		}, labels),
		solarPowerWh: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_solar_power_wh",
			Help: "Cumulative solar power generation in watt-hours",
		}, labels),
		gridPower: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_grid_power_watts",
			Help: "Current AC grid input power in watts",
		}, labels),
		gridPowerWh: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_grid_power_wh",
			Help: "Cumulative grid power input in watt-hours",
		}, labels),
		acOutputPower: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_output_power_watts",
			Help: "Current AC output power in watts",
		}, labels),
		acOutputPowerWh: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_output_power_wh",
			Help: "Cumulative AC output power in watt-hours",
		}, labels),
		dcOutputPower: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_dc_output_power_watts",
			Help: "Current DC output power in watts",
		}, labels),
		dcOutputPowerWh: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_dc_output_power_wh",
			Help: "Cumulative DC output power in watt-hours",
		}, labels),
		batteryPercent: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_battery_percent",
			Help: "Total battery charge percentage",
		}, labels),
		acOutputOn: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_output_on",
			Help: "Whether AC output is enabled (1=on, 0=off)",
		}, labels),
		dcOutputOn: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_dc_output_on",
			Help: "Whether DC output is enabled (1=on, 0=off)",
		}, labels),
		acInputVoltage: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_input_voltage",
			Help: "AC input voltage",
		}, labels),
		acInputFreq: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_input_frequency_hz",
			Help: "AC input frequency in Hz",
		}, labels),
		acOutputVoltage: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_output_voltage",
			Help: "AC output/inverter voltage",
		}, labels),
		acOutputFreq: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bluetti_ac_output_frequency_hz",
			Help: "AC output/inverter frequency in Hz",
		}, labels),
	}

	prometheus.MustRegister(
		m.solarPower, m.solarPowerWh,
		m.gridPower, m.gridPowerWh,
		m.acOutputPower, m.acOutputPowerWh,
		m.dcOutputPower, m.dcOutputPowerWh,
		m.batteryPercent,
		m.acOutputOn, m.dcOutputOn,
		m.acInputVoltage, m.acInputFreq,
		m.acOutputVoltage, m.acOutputFreq,
	)

	return m
}

func (m *metrics) getIntegrator(key string) *integrator {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.integrators[key]; !ok {
		m.integrators[key] = &integrator{}
	}
	return m.integrators[key]
}

func (m *metrics) handleMessage(_ mqtt.Client, msg mqtt.Message) {
	matches := topicRe.FindStringSubmatch(msg.Topic())
	if matches == nil {
		return
	}

	deviceType := matches[1]
	serialNumber := matches[2]
	field := matches[3]
	payload := string(msg.Payload())
	labels := prometheus.Labels{"device_type": deviceType, "serial_number": serialNumber}
	intKey := fmt.Sprintf("%s-%s/%s", deviceType, serialNumber, field)

	switch field {
	case "dc_input_power":
		val := parseFloat(payload)
		m.solarPower.With(labels).Set(val)
		wh := m.getIntegrator(intKey).add(val)
		m.solarPowerWh.With(labels).Set(wh)

	case "ac_input_power":
		val := parseFloat(payload)
		m.gridPower.With(labels).Set(val)
		wh := m.getIntegrator(intKey).add(val)
		m.gridPowerWh.With(labels).Set(wh)

	case "ac_output_power":
		val := parseFloat(payload)
		m.acOutputPower.With(labels).Set(val)
		wh := m.getIntegrator(intKey).add(val)
		m.acOutputPowerWh.With(labels).Set(wh)

	case "dc_output_power":
		val := parseFloat(payload)
		m.dcOutputPower.With(labels).Set(val)
		wh := m.getIntegrator(intKey).add(val)
		m.dcOutputPowerWh.With(labels).Set(wh)

	case "total_battery_percent":
		m.batteryPercent.With(labels).Set(parseFloat(payload))

	case "ac_output_on":
		if payload == "ON" {
			m.acOutputOn.With(labels).Set(1)
		} else {
			m.acOutputOn.With(labels).Set(0)
		}

	case "dc_output_on":
		if payload == "ON" {
			m.dcOutputOn.With(labels).Set(1)
		} else {
			m.dcOutputOn.With(labels).Set(0)
		}

	case "ac_input_voltage":
		m.acInputVoltage.With(labels).Set(parseFloat(payload))

	case "ac_input_frequency", "internal_ac_input_frequency":
		m.acInputFreq.With(labels).Set(parseFloat(payload))

	case "internal_ac_voltage", "ac_output_voltage":
		m.acOutputVoltage.With(labels).Set(parseFloat(payload))

	case "ac_output_frequency", "internal_ac_frequency":
		m.acOutputFreq.With(labels).Set(parseFloat(payload))
	}
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func main() {
	broker := flag.String("broker", "tcp://localhost:1883", "MQTT broker URL")
	listen := flag.String("listen", ":9198", "Prometheus metrics listen address")
	flag.Parse()

	log.Printf("connecting to MQTT broker %s", *broker)

	m := newMetrics()

	opts := mqtt.NewClientOptions().
		AddBroker(*broker).
		SetClientID("bluetti-exporter").
		SetAutoReconnect(true).
		SetOnConnectHandler(func(c mqtt.Client) {
			log.Println("connected to MQTT broker, subscribing to bluetti/state/#")
			c.Subscribe("bluetti/state/#", 0, m.handleMessage)
		})

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("failed to connect to MQTT broker: %v", token.Error())
	}

	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<html><head><title>Bluetti Exporter</title></head>
<body><h1>Bluetti Exporter</h1><p><a href="/metrics">Metrics</a></p></body></html>`)
	})

	go func() {
		log.Printf("serving metrics on %s", *listen)
		if err := http.ListenAndServe(*listen, nil); err != nil {
			log.Fatalf("http server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("shutting down")
	client.Disconnect(1000)
}
