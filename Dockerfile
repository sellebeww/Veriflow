# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Vassel Goleyu
FROM node:26.15.0-bookworm-slim AS web-build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27.5-bookworm AS go-build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/veriflow-server/ ./cmd/veriflow-server/
COPY server/ ./server/
COPY core/ ./core/
COPY internal/quicknet/ ./internal/quicknet/
RUN CGO_ENABLED=0 go build -trimpath -o /out/veriflow-server ./cmd/veriflow-server

FROM scratch
WORKDIR /app
COPY --from=go-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-build /out/veriflow-server /app/veriflow-server
COPY --from=web-build /src/web/dist /app/web/dist
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/veriflow-server"]
