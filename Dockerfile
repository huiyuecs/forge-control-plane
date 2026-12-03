ARG GO_VERSION=1.26.2
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /forge ./cmd/forge-control-plane
FROM scratch
COPY --from=build /forge /forge
COPY web /web
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/forge", "-addr", "0.0.0.0:8080", "-web", "/web"]
