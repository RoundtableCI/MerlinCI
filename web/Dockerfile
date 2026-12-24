# The landing page and console. Built from the repository root (the host's
# RAILWAY_DOCKERFILE_PATH points here), so paths below start with web/.
FROM node:22-alpine AS build
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM caddy:2-alpine
COPY --from=build /web/dist /srv
# Serve the built files; any other path gets index.html so the console's own
# routes (/console/...) load when opened directly.
RUN printf ':{$PORT:8080} {\n\troot * /srv\n\tencode gzip\n\ttry_files {path} /index.html\n\tfile_server\n}\n' > /etc/caddy/Caddyfile
