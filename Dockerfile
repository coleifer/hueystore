FROM golang:1.25 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /hueystore ./cmd/hueystore

FROM gcr.io/distroless/static
COPY --from=build /hueystore /hueystore
VOLUME /data
ENTRYPOINT ["/hueystore", "-addr", "0.0.0.0:6377", "-dir", "/data"]
