# syntax=docker/dockerfile:1
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM nginx:1.27-alpine
RUN apk add --no-cache openssl \
 && rm -f /etc/nginx/conf.d/default.conf
COPY nginx/nginx.conf /etc/nginx/nginx.conf
COPY nginx/security-headers.conf /etc/nginx/security-headers.conf
COPY nginx/templates/ /etc/nginx/templates/
COPY nginx/10-certs.sh /docker-entrypoint.d/05-certs.sh
RUN chmod +x /docker-entrypoint.d/05-certs.sh
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080 8443
