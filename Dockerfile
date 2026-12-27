# Cross-compiled on the build platform, so arm64 needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /civo-exporter .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /civo-exporter /civo-exporter
EXPOSE 9877
ENTRYPOINT ["/civo-exporter"]
