FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /c2forge-server ./cmd/server && CGO_ENABLED=0 go build -o /c2forge-agent ./cmd/agent

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /c2forge-server .
COPY --from=builder /c2forge-agent .
EXPOSE 8443
ENTRYPOINT ["./c2forge-server"]
