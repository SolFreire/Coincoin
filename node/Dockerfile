FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/coincoin-node ./cmd/coincoin-node

FROM alpine:3.22
RUN apk add --no-cache iptables iproute2-tc && mkdir /data && chown nobody /data
COPY --from=build /out/coincoin-node /usr/local/bin/coincoin-node
USER nobody
ENTRYPOINT ["coincoin-node"]
