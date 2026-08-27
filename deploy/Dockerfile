FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /rail-schedule ./cmd/server
FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
WORKDIR /app
COPY --from=build /rail-schedule /usr/local/bin/rail-schedule
COPY configs/config.yaml configs/config.yaml
EXPOSE 8216
ENTRYPOINT ["rail-schedule"]
