FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /out/alert-engine ./cmd/app

FROM debian:bookworm-slim
COPY --from=build /out/alert-engine /usr/local/bin/alert-engine
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/alert-engine", "serve"]
