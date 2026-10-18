# day006/api/Dockerfile と同じマルチステージビルド（day004/app-go/Dockerfile にコメントの詳細）
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /api .

FROM scratch
COPY --from=build /api /api
ENV PORT=8080
EXPOSE 8080
USER 65534
ENTRYPOINT ["/api"]
