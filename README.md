# bluetti-exporter

A Prometheus exporter for Bluetti power stations. Subscribes to MQTT topics published by [bluetti_mqtt](https://github.com/warhammerkid/bluetti_mqtt) and exposes device metrics for Prometheus scraping.

Inspired by [this gist](https://gist.github.com/warhammerkid/64a2a826b7aff65241246372364aca2d) from the same author as bluetti_mqtt.

## Metrics

| Metric | Description |
|--------|-------------|
| `bluetti_solar_power_watts` | DC/solar input power |
| `bluetti_solar_power_wh` | Cumulative solar energy (trapezoidal integration) |
| `bluetti_grid_power_watts` | AC grid input power |
| `bluetti_grid_power_wh` | Cumulative grid energy |
| `bluetti_ac_output_power_watts` | AC output power |
| `bluetti_ac_output_power_wh` | Cumulative AC output energy |
| `bluetti_dc_output_power_watts` | DC output power |
| `bluetti_dc_output_power_wh` | Cumulative DC output energy |
| `bluetti_battery_percent` | Battery charge percentage |
| `bluetti_ac_output_on` | AC output enabled (1/0) |
| `bluetti_dc_output_on` | DC output enabled (1/0) |
| `bluetti_ac_input_voltage` | Grid voltage |
| `bluetti_ac_input_frequency_hz` | Grid frequency |
| `bluetti_ac_output_voltage` | Inverter voltage |
| `bluetti_ac_output_frequency_hz` | Inverter frequency |

All metrics are labeled with `device_type` and `serial_number`, extracted from the MQTT topic pattern `bluetti/state/{DEVICE_TYPE}-{SERIAL}/{field}`.

Energy counters (the `_wh` metrics) use trapezoidal numerical integration over time between MQTT messages, with a 120-second dropout threshold to avoid counting stale data.

## Usage

### Binary

```bash
go build -o bluetti-exporter .
./bluetti-exporter --broker tcp://localhost:1883 --listen :9198
```

### Docker

```bash
docker build -t webvictim/bluetti-exporter .
docker run -d --name bluetti-exporter --network host webvictim/bluetti-exporter --broker tcp://localhost:1883
```

For arm64 hosts (e.g. Raspberry Pi):

```bash
docker build --platform linux/arm64 -t webvictim/bluetti-exporter .
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--broker` | `tcp://localhost:1883` | MQTT broker URL |
| `--listen` | `:9198` | Address to serve Prometheus metrics |

## Prometheus Configuration

```yaml
- job_name: 'bluetti-exporter'
  scrape_interval: 15s
  static_configs:
    - targets: ['artemis:9198']
```

## Prerequisites

Requires [bluetti_mqtt](https://github.com/warhammerkid/bluetti_mqtt) (or a compatible fork) running and publishing to the same MQTT broker. The exporter subscribes to `bluetti/state/#` and parses all incoming device messages.

## Architecture

```
Bluetti AC70 ──BLE──▶ bluetti_mqtt ──MQTT──▶ mosquitto ──MQTT──▶ bluetti-exporter ──HTTP──▶ Prometheus
```
