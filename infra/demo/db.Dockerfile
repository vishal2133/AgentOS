FROM postgres:18-alpine
COPY infra/docker/init.sql /docker-entrypoint-initdb.d/01-role.sql
