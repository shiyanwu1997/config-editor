# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w \
    -X 'config-editor/internal/version.Version=${VERSION}' \
    -X 'config-editor/internal/version.Commit=${COMMIT}' \
    -X 'config-editor/internal/version.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)'" \
    -o /out/config-editor .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/config-editor /usr/local/bin/config-editor
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/config-editor"]
CMD ["-host", "0.0.0.0", "-port", "8080"]
