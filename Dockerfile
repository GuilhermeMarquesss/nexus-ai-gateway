FROM golang:1.27.5 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /gateway ./cmd/gateway

FROM scratch
COPY --from=build /gateway /gateway
USER 65532:65532
ENTRYPOINT ["/gateway"]
