FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./examples/deployment/server && CGO_ENABLED=0 go build -trimpath -o /out/client ./examples/deployment/client

FROM scratch
COPY --from=build /out/server /server
COPY --from=build /out/client /client
USER 65532:65532
EXPOSE 50051
ENTRYPOINT ["/server"]
