# Build stage
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY app/ .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/gradeops .

# Runtime stage: no shell, no package manager, non-root user
FROM scratch
COPY --from=build /out/gradeops /gradeops
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/gradeops"]
