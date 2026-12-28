FROM node:22.24.0-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS frontend
WORKDIR /app

# Bake a base path into the frontend build, for a subpath install.
# Empty means the root. Pass it at build time, for example:
# docker build --build-arg VITE_BASE_PATH=/sub .
ARG VITE_BASE_PATH=""

RUN npm install -g pnpm@10.34.10

COPY package.json pnpm-lock.yaml ./
RUN --mount=type=cache,id=pnpm,target=/pnpm/store pnpm install --frozen-lockfile

COPY . .
RUN VITE_BASE_PATH="$VITE_BASE_PATH" pnpm run build

FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS backend
WORKDIR /app

# Create the non-root user for the final image.
RUN groupadd -g 10001 garage-webui && \
    useradd -u 10001 -g garage-webui -s /usr/sbin/nologin -M garage-webui

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
COPY --from=frontend /app/dist ./ui/dist
RUN make

FROM scratch

COPY --from=alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=backend /app/main /bin/main
COPY --from=backend /etc/passwd /etc/passwd
COPY --from=backend /etc/group /etc/group

HEALTHCHECK --interval=5m --timeout=2s --retries=3 --start-period=15s CMD [ \
    "/bin/main", "-healthcheck" \
]

USER 10001:10001

ENTRYPOINT [ "main" ]
