FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY signatures signatures
RUN CGO_ENABLED=0 go build -trimpath -o /shield ./cmd/artexfight
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown 65532 /data
COPY --from=build /shield /shield
USER 65532:65532
ENTRYPOINT ["/shield"]
