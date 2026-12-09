FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /gumchord .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && addgroup -g 10001 app && adduser -D -u 10001 -G app app && mkdir -p /app/storage /data && chown -R app:app /app /data
WORKDIR /app
COPY --from=build /gumchord /app/gumchord
COPY --chown=app:app public /app/public
ENV APP_ENV=production APP_DEBUG=false APP_BASE_PATH=/app SERVER_HOST=0.0.0.0 SERVER_PORT=8080 DATABASE_URL=sqlite:///data/gumchord.sqlite SESSION_DRIVER=database CACHE_STORE=database QUEUE_CONNECTION=sync OTEL_SDK_DISABLED=true
USER app
EXPOSE 8080
VOLUME ["/data"]
CMD ["/app/gumchord", "serve"]
