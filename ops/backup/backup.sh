#!/bin/sh
# 旅书的每日备份：数据库和附件一起，加密后存到站外（restic）。说明见 ops/README.md。
#   backup run      一直运行：每天备份一次，每周恢复演练一次（容器默认）
#   backup once     现在备份一次
#   backup drill    现在演练一次：把最近的备份恢复到临时数据库里核对，不碰正式数据
#   backup health   容器的健康检查
# 任何输出都不带密码、仓库地址和用户内容。
set -eu
umask 077

data=${BACKUP_DATA:-/data}
state=${BACKUP_STATE:-/var/lib/backup}
tag=travelpaper
mkdir -p "$state"

say() { echo "$(date -u +%FT%TZ) $*"; }
age() { [ -f "$1" ] && echo $(($(date +%s) - $(stat -c %Y "$1"))) || echo 999999999; }
configured() { [ -n "${RESTIC_REPOSITORY:-}" ] && [ -n "${RESTIC_PASSWORD:-}" ]; }
partly() { [ -n "${RESTIC_REPOSITORY:-}${RESTIC_PASSWORD:-}" ]; }

# restic 的错误里会有仓库地址：只留在容器里，不进日志。
quiet() {
    if "$@" > "$state/last.log" 2>&1; then return 0; else rc=$?; fi
    say "失败：$1 $2（退出码 $rc，详情在容器里的 $state/last.log）"
    return $rc
}

open_repository() {
    if restic cat config > "$state/last.log" 2>&1; then return 0; else rc=$?; fi
    # 10 是「仓库还不存在」。别的错误（密码不对、连不上）绝不能新建一个。
    [ $rc -eq 10 ] || { say "打不开备份仓库（退出码 $rc）"; return 1; }
    quiet restic init || return 1
    say "新建了备份仓库"
}

once() {
    work=$(mktemp -d)
    # 先导出数据库，再读文件：导出之后新加的文件只会多，不会少。
    if quiet pg_dump -Fc --no-owner --no-acl -f "$work/db.dump" \
        && quiet pg_restore --list "$work/db.dump" \
        && open_repository \
        && mv "$work/db.dump" "$state/db.dump" \
        && quiet restic backup --host "$tag" --tag "$tag" "$state/db.dump" "$data" \
        && quiet restic forget --host "$tag" --tag "$tag" --prune \
            --keep-daily 14 --keep-weekly 8 --keep-monthly 12; then
        touch "$state/ok"
        say "备份完成"
        rc=0
    else
        say "备份失败"
        rc=1
    fi
    rm -rf "$work" "$state/db.dump"
    return $rc
}

drill() {
    work=$(mktemp -d)
    if drill_in "$work"; then rc=0; touch "$state/drilled"; say "恢复演练通过"; else rc=1; say "恢复演练失败"; fi
    [ -f "$work/pg/postmaster.pid" ] && gosu postgres pg_ctl -D "$work/pg" -m immediate stop > /dev/null 2>&1
    rm -rf "$work"
    return $rc
}

drill_in() {
    work=$1
    chmod 755 "$work"
    quiet restic restore latest --host "$tag" --tag "$tag" --include "$state/db.dump" --target "$work/out" || return 1
    dump="$work/out$state/db.dump"
    [ -s "$dump" ] || { say "备份里没有数据库"; return 1; }
    mkdir "$work/pg" "$work/run"
    chown postgres "$work/pg" "$work/run"
    # 临时库只开本机的 socket，和正式库没有任何连接。
    quiet gosu postgres initdb -D "$work/pg" -U postgres --auth=trust || return 1
    quiet gosu postgres pg_ctl -D "$work/pg" -w -o "-c listen_addresses='' -k $work/run -c fsync=off" \
        -l "$work/run/log" start || return 1
    local_db() { env -u PGPASSWORD PGHOST="$work/run" PGUSER=postgres PGDATABASE=postgres "$@"; }
    quiet local_db pg_restore --exit-on-error --no-owner --no-acl -d postgres "$dump" || return 1
    # 数据库里登记着的每个附件和照片，都要能在同一份备份里找到。
    local_db psql -qAt -v ON_ERROR_STOP=1 > "$work/wanted" 2> "$state/last.log" <<'SQL' || return 1
SELECT data->>'_object' FROM tp_attachments WHERE deleted_at IS NULL
UNION SELECT id::text FROM album_photos WHERE state = 'ready'
SQL
    if [ "${ATTACHMENT_STORAGE:-local}" = local ]; then
        restic ls latest --host "$tag" --tag "$tag" 2> "$state/last.log" \
            | grep -oE '[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}' | sort -u > "$work/have" || true
        missing=$(sort -u "$work/wanted" | comm -23 - "$work/have" | wc -l | tr -d ' ')
        [ "$missing" = 0 ] || { say "备份里少了 $missing 个文件"; return 1; }
    fi
    # 抽读一部分内容，核对没有损坏。
    quiet restic check --read-data-subset=5% || return 1
    say "恢复出 $(local_db psql -qAtc 'SELECT count(*) FROM tp_books') 本旅书、$(wc -l < "$work/wanted" | tr -d ' ') 个文件"
}

health() {
    # 没配置就不算坏：应用照常部署，只是没有备份。
    if ! partly; then echo "没有配置备份"; return 0; fi
    [ "$(age "$state/ok")" -lt 93600 ] || { echo "超过 26 小时没有成功的备份"; return 1; }
    [ "$(age "$state/drilled")" -lt 777600 ] || { echo "超过 9 天没有通过恢复演练"; return 1; }
    echo ok
}

run() {
    trap 'exit 0' TERM INT
    if ! partly; then
        say "没有配置备份（BACKUP_REPOSITORY、BACKUP_PASSWORD），什么也不做"
        while :; do sleep 3600 & wait $!; done
    fi
    configured || { say "BACKUP_REPOSITORY 和 BACKUP_PASSWORD 要一起填"; exit 1; }
    [ "${ATTACHMENT_STORAGE:-local}" = local ] || say "注意：附件在 S3 里，这里只备份数据库"
    # 容器刚起来就备份一次，所以每次部署都会先留一份。之后每天一次，失败了一小时后再试。
    while :; do
        if [ "$(age "$state/ok")" -ge 86400 ]; then once || true; fi
        if [ -f "$state/ok" ] && [ "$(age "$state/drilled")" -ge 604800 ]; then drill || true; fi
        sleep 3600 & wait $!
    done
}

case "${1:-run}" in
    run) run ;;
    once) configured || { echo "没有配置备份" >&2; exit 1; }; once ;;
    drill) configured || { echo "没有配置备份" >&2; exit 1; }; drill ;;
    health) health ;;
    *) echo "用法：backup run|once|drill|health" >&2; exit 2 ;;
esac
