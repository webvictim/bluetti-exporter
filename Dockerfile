FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -o /bluetti-exporter .

FROM alpine:3.20
COPY --from=builder /bluetti-exporter /bluetti-exporter
EXPOSE 9198
ENTRYPOINT ["/bluetti-exporter"]
