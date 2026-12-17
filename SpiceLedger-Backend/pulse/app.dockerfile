FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o pulse-server ./pulse/cmd/pulse

FROM alpine:3.19

# tzdata: Asia/Kolkata cron schedules; ca-certificates: HTTPS to Spicesinfo and Spices Board.
RUN apk add --no-cache tzdata ca-certificates wget

WORKDIR /app

COPY --from=builder /build/pulse-server .

RUN addgroup -g 1000 app && adduser -D -u 1000 -G app app
USER app

EXPOSE 50053

HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=5 \
  CMD wget -qO- http://127.0.0.1:50053/health >/dev/null || exit 1

CMD ["./pulse-server"]
