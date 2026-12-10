FROM --platform=$BUILDPLATFORM golang:1.25 AS build
ARG TARGETOS TARGETARCH VERSION
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
                go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /hueystore ./cmd/hueystore

FROM gcr.io/distroless/static
COPY --from=build /hueystore /hueystore
VOLUME /data
EXPOSE 6377
ENTRYPOINT ["/hueystore", "-addr", "0.0.0.0:6377", "-dir", "/data"]
