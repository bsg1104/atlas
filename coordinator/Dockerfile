# syntax=docker/dockerfile:1
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY gen/go /src/gen/go
COPY coordinator /src/coordinator
WORKDIR /src/coordinator
RUN go mod download && CGO_ENABLED=0 go build -o /coordinator ./cmd/coordinator

FROM gcr.io/distroless/static-debian12
COPY --from=build /coordinator /coordinator
EXPOSE 50051
ENTRYPOINT ["/coordinator"]
