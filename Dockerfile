# syntax=docker/dockerfile:1

# Build stage always runs on the runner's native architecture (BUILDPLATFORM)
# and cross-compiles for TARGETOS/TARGETARCH, so multi-arch builds need no QEMU.
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/glab-operator ./cmd/manager

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=builder /out/glab-operator /glab-operator

EXPOSE 8080 8081
USER nonroot:nonroot
ENTRYPOINT ["/glab-operator"]
