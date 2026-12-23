# 和 docker-compose.coolify.yml 的数据库同一个大版本：pg_dump 和演练用的临时库都从这里来。
FROM postgres:16-alpine
RUN apk add --no-cache restic jq
COPY backup.sh /usr/local/bin/backup
HEALTHCHECK --interval=5m --timeout=10s --start-period=1h CMD ["backup", "health"]
ENTRYPOINT ["backup"]
CMD ["run"]
