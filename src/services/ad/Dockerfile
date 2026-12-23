FROM bufbuild/buf:latest AS codegen
WORKDIR /src
COPY buf.yaml buf.gen.yaml buf.lock ./
COPY api/ api/
COPY gen/go/go.mod gen/go/go.sum gen/go/
RUN buf generate

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY --from=codegen /src/gen/go/ gen/go/
COPY libs/goplatform/ libs/goplatform/
COPY src/services/ad/ src/services/ad/
WORKDIR /src/src/services/ad
RUN CGO_ENABLED=0 go build -o /out/ad ./cmd/ad

FROM alpine:3 AS final
WORKDIR /app
COPY --from=build /out/ad /app/ad
ENV GRPC_ADDR=:9101
ENV HTTP_ADDR=:8101
EXPOSE 9101 8101
ENTRYPOINT ["/app/ad"]
