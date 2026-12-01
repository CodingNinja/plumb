# syntax=docker/dockerfile:1
ARG NODE=22
FROM --platform=linux/amd64 node:22-alpine AS build
RUN npm ci \
  && npm run build
FROM build AS test
FROM nginx:1.27@sha256:abc
FROM scratch
