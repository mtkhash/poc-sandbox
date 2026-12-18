# day006/api/Dockerfile と同じマルチステージビルド（day004/app-go/Dockerfile にコメントの詳細）
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /api .

FROM scratch
# scratch には CA の証明書の一覧がない。外へ https で通信する（GitHub の OAuth。ステップ5）と
# x509: certificate signed by unknown authority で失敗したので、ビルドの段（Alpine）から写す
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /api /api
ENV PORT=8080
EXPOSE 8080
USER 65534
ENTRYPOINT ["/api"]
