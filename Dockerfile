FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY signatures signatures
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /shield ./cmd/artexfight
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown 65532 /data
COPY --from=build /shield /shield
COPY LICENSE /licenses/ArtexFight-LICENSE
COPY licenses/ /licenses/
USER 65532:65532
ENTRYPOINT ["/shield"]
