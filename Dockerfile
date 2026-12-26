# The test and build stages share the same digest-pinned Go image.
FROM golang@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=go_ca \
    if [ -f /run/secrets/go_ca ]; then export SSL_CERT_FILE=/run/secrets/go_ca; fi; \
    go mod download && go mod verify
ENV CGO_ENABLED=0 GOPROXY=off
COPY . .

FROM source AS test
CMD ["go", "test", "-count=1", "./..."]

FROM source AS build
RUN go build -mod=readonly -trimpath -ldflags "-X main.version=v$(cat VERSION)" -o /out/lana2a ./cmd/lana2a \
    && sh scripts/notices.sh > /out/THIRD_PARTY.txt \
    && cp LICENSE NOTICE /out/ \
    && chmod 644 /out/LICENSE /out/NOTICE /out/THIRD_PARTY.txt

FROM scratch AS cli
LABEL org.opencontainers.image.source="https://github.com/atakankizilyuce/lana2a" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /out/ /app/
USER 65532:65532
ENTRYPOINT ["/app/lana2a"]
CMD ["version"]
