FROM node:24-bookworm-slim AS build
WORKDIR /src
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ ./
RUN npm run build

FROM node:24-bookworm-slim
WORKDIR /app
ENV NODE_ENV=production
ENV HOST=0.0.0.0
ENV PORT=8000
COPY --from=build /src/dist ./dist
COPY --from=build /src/node_modules ./node_modules
COPY --from=build /src/package.json ./
# ビルドコンテキストが umask 077 だと package.json が 0600 のまま残る。
# USER node から読めず、起動時に ERR_INVALID_PACKAGE_CONFIG になる。
RUN chmod -R a+rX /app
USER node
EXPOSE 8000
CMD ["node", "./dist/server/entry.mjs"]
