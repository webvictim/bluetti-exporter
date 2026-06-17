# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

A Prometheus exporter for Bluetti power stations. Subscribes to MQTT topics from `bluetti_mqtt` and exposes Prometheus-compatible metrics on HTTP.

## Build and Run

```bash
go build -o bluetti-exporter .
./bluetti-exporter --broker tcp://localhost:1883 --listen :9198
```

## Docker

```bash
docker build -t webvictim/bluetti-exporter .
docker run --network host webvictim/bluetti-exporter --broker tcp://localhost:1883
```

## Architecture

Single-file Go binary (`main.go`). Key components:

- **MQTT subscription**: connects to broker, subscribes to `bluetti/state/#`, dispatches messages by field name
- **Prometheus metrics**: GaugeVec instances labeled by `device_type` and `serial_number`
- **Energy integration**: `integrator` struct uses trapezoidal integration to accumulate watt-hours from instantaneous power readings (120s staleness threshold)
- **Topic parsing**: regex `^bluetti/state/([^-]+)-(\d+)/(.+)$` extracts device type, serial, and field name

## MQTT Topic Format

Published by `bluetti_mqtt`: `bluetti/state/{DEVICE_TYPE}-{SERIAL_NUMBER}/{field_name}`

Fields handled: `dc_input_power`, `ac_input_power`, `ac_output_power`, `dc_output_power`, `total_battery_percent`, `ac_output_on`, `dc_output_on`, `ac_input_voltage`, `ac_input_frequency`, `internal_ac_voltage`, `ac_output_voltage`, `ac_output_frequency`, `internal_ac_frequency`, `internal_ac_input_frequency`.

## Deployment

Runs as a Docker container on artemis (Raspberry Pi 5, arm64). Requires mosquitto and bluetti_mqtt running on the same host. Prometheus on zeus scrapes `artemis:9198/metrics`.
