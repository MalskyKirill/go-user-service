
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.* ./

RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -mod=mod -trimpath -o /out/go-microservice .

FROM alpine:3.23

RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app

COPY --from=builder /out/go-microservice /usr/local/bin/go-microservice

USER app

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/go-microservice"]
