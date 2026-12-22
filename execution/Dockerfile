FROM golang@sha256:699337d620559a59b4a2bb298ad59611e535d2ee755a34cf2d2a98f37578dc80 AS compiler
USER 65534:65534
ENV HOME=/tmp GOCACHE=/tmp/go-build GOTOOLCHAIN=local GOPROXY=off GOMAXPROCS=2
RUN go build -mod=readonly testing testing/internal/testdeps encoding/json os/exec crypto/sha256 fmt go/parser go/ast log sort reflect io/fs path/filepath && \
    tar -C /tmp -cf /tmp/standard.tar go-build
FROM golang@sha256:699337d620559a59b4a2bb298ad59611e535d2ee755a34cf2d2a98f37578dc80
COPY --from=compiler --chmod=444 /tmp/standard.tar /standard.tar
