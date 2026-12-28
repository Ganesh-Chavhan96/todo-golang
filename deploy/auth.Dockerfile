# Image of the auth service. The build context is the repository root.
FROM golang:1.27.5 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth ./cmd/auth \
    && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/auth /auth
# A new named volume takes its owner from here.
COPY --from=build --chown=65532:65532 /out/data /data
EXPOSE 8081 9091
ENTRYPOINT ["/auth"]
