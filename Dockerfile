# syntax=docker/dockerfile:1

FROM golang:1.26.11-alpine3.23 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X main.buildVersion=${VERSION} -X main.buildCommit=${COMMIT}" \
    -o /out/server ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w" \
    -o /out/seed-users ./cmd/seed-users

FROM alpine:3.25.0

RUN addgroup -S pvkg && adduser -S -G pvkg pvkg

COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/seed-users /usr/local/bin/seed-users
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 0555 /usr/local/bin/docker-entrypoint.sh

USER pvkg
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
