# syntax=docker/dockerfile:1

# Shared base: dependency cache. Both the dev and build stages branch
# from here so `npm ci` only ever runs once.
FROM node:22-alpine AS base
WORKDIR /app
COPY src/frontend/package.json src/frontend/package-lock.json ./
RUN npm ci

# ---- development ----
# No source copied in - bind-mount src/frontend at /app at runtime (see
# compose.yaml's `frontend-dev` service) and this runs the Nuxt dev
# server with HMR against it.
FROM base AS dev
ENV HOST=0.0.0.0
EXPOSE 8092
CMD ["npm", "run", "dev", "--", "--port", "8092", "--host", "0.0.0.0"]

# ---- build ----
FROM base AS build
COPY src/frontend .
RUN npm run build

# ---- production ----
# Nitro's node-server preset (Nuxt's default) bundles the server's own
# dependencies into .output, so the runtime image needs nothing but
# Node itself and that directory - no node_modules, no package manager,
# no shell.
# Digest-pinned so a rebuild is reproducible; refreshed by the weekly
# security run (2026-11-30: libzstd1, CVE-2026-124851; 2026-12-07: libssl3t64
# 3.5.10-1~deb13u1, CVE-2026-107494 / CVE-2026-124709).
FROM gcr.io/distroless/nodejs22-debian13@sha256:1a4f58226876001beb4167cae60dd69cc8b0517d75f5459ca2072269f54fd3b2 AS production
WORKDIR /app
COPY --from=build /app/.output ./.output
ENV HOST=0.0.0.0
ENV PORT=8092
ENV NODE_ENV=production
EXPOSE 8092
CMD [".output/server/index.mjs"]
