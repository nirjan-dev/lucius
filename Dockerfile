FROM golang:1.27.5-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/lucius ./cmd/lucius

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/lucius /usr/local/bin/lucius
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/lucius"]
