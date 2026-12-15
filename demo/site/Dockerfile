# syntax=docker/dockerfile:1

# The sample site, alone: the standard library and nothing else, so the module's own
# dependencies are never downloaded. Built from the repository's root:
#
#   docker build -f demo/site/Dockerfile .
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY demo/site ./demo/site
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w" -o /out/site ./demo/site

FROM alpine:latest
# A statio reached over TLS, as one running anywhere but beside it is.
RUN apk add --no-cache ca-certificates
COPY --from=build /out/site /usr/local/bin/site
EXPOSE 8081
ENTRYPOINT ["site"]
