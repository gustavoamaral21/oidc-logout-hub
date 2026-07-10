# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hub ./cmd/hub \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./examples/app

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/hub /out/app /usr/local/bin/
USER app
EXPOSE 8080 9000
ENTRYPOINT ["hub"]
