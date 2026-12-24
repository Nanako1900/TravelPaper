#!/bin/sh
# 旅书的每日备份：数据库和附件一起，加密后存到站外（restic）。说明见 ops/README.md。
#   backup run      一直运行：每天备份一次，每周恢复演练一次（容器默认）
#   backup once     现在备份一次（会按保留规则清理）
#   backup keep     现在备份一次，并且一直留着：部署带数据迁移的版本之前用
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

# 同一时间只跑一件：自动的和手动的共用临时文件，也共用仓库的锁。
alone() {
    exec 9> "$state/lock"
    flock 9
    "$@"
}

# once [keep]：keep 是手动备份，不参加自动清理。
once() {
    work=$(mktemp -d)
    if back_up "$work" "${1:-}"; then
        rc=0
        touch "$state/ok"
        [ -f "$state/first" ] || touch "$state/first"
        say "备份完成"
    else
        rc=1
        say "备份失败"
    fi
    rm -rf "$work" "$state/db.dump"
    [ $rc -eq 0 ] || return $rc
    # 新的一份已经存好了；清理旧的不成功单独说，不算备份失败。
    prune || true
}

prune() {
    quiet restic unlock || return 1
    if quiet restic forget --host "$tag" --tag "$tag" --keep-tag keep --prune \
        --keep-daily 14 --keep-weekly 8 --keep-monthly 12; then
        touch "$state/pruned"
    else
        say "旧备份没有清理成，一小时后再试"
        return 1
    fi
}

back_up() {
    work=$1
    # 先导出数据库，再读文件：导出之后新加的文件只会多，不会少。
    quiet pg_dump -Fc --no-owner --no-acl --exclude-table-data='*.tp_feedback*' -f "$work/db.dump" || return 1
    quiet pg_restore --list "$work/db.dump" || return 1
    open_repository || return 1
    # 上一次中途被停掉会留下锁。这里只清掉过期的，正在用的不动。
    quiet restic unlock || return 1
    mv "$work/db.dump" "$state/db.dump"
    set -- "$state/db.dump" "$data" ${2:+--tag "$2"}
    restic backup --json --host "$tag" --tag "$tag" "$@" > "$work/out" 2> "$state/last.log" || {
        say "失败：restic backup（退出码 $?，详情在容器里的 $state/last.log）"
        return 1
    }
    # 少了要备份的文件，restic 只提示一句：自己核对这一份里确实有数据库。
    id=$(jq -r 'select(.message_type == "summary") | .snapshot_id' "$work/out")
    size=$(stat -c %s "$state/db.dump")
    restic ls --json "$id" "$state/db.dump" 2> "$state/last.log" \
        | jq -e --arg p "$state/db.dump" --argjson n "$size" 'select(.path == $p and .size == $n)' > /dev/null \
        || { say "这一份备份里没有完整的数据库"; return 1; }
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
    quiet restic unlock || return 1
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
    # 登记着的每个附件和照片原件，都要在同一份备份里，大小也对。
    # 照片原件按原样存，大小相等；附件存的时候外面多一层，不会比登记的小。
    local_db psql -qAt -F ' ' -v ON_ERROR_STOP=1 > "$work/wanted" 2> "$state/last.log" <<'SQL' || return 1
SELECT data->>'_object', 'min', data->>'size' FROM tp_attachments WHERE deleted_at IS NULL
UNION ALL SELECT 'album/' || book_id || '/' || id || '/original', 'exact', size::text FROM album_photos WHERE state = 'ready'
SQL
    if [ "${ATTACHMENT_STORAGE:-local}" = local ]; then
        restic ls --json latest --host "$tag" --tag "$tag" > "$work/ls" 2> "$state/last.log" \
            || { say "列不出备份里的文件"; return 1; }
        jq -r --arg root "$data/.local/attachments/" \
            'select(.type == "file" and (.path | startswith($root))) | "\(.path | ltrimstr($root)) \(.size)"' \
            "$work/ls" > "$work/have" || return 1
        bad=$(awk 'FILENAME == ARGV[1] { have[$1] = $2; next }
            !($1 in have) || ($2 == "exact" ? have[$1] != $3 : have[$1] < $3 + 0) { n++ } END { print n + 0 }' \
            "$work/have" "$work/wanted")
        [ "$bad" = 0 ] || { say "备份里有 $bad 个文件不见了或大小不对"; return 1; }
    fi
    # 抽读一部分内容，核对没有损坏。
    quiet restic check --read-data-subset=5% || return 1
    say "恢复出 $(local_db psql -qAtc 'SELECT count(*) FROM tp_books') 本旅书、$(wc -l < "$work/wanted" | tr -d ' ') 个文件"
}

health() {
    # 没配置就不算坏：应用照常部署，只是没有备份。
    if ! partly; then echo "没有配置备份"; return 0; fi
    [ "$(age "$state/ok")" -lt 93600 ] || { echo "超过 26 小时没有成功的备份"; return 1; }
    # 刚部署的容器还没有清理过，从第一次备份算起。
    since=$state/pruned
    [ -f "$since" ] || since=$state/first
    [ "$(age "$since")" -lt 345600 ] || { echo "超过 4 天没能清理旧备份"; return 1; }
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
        if [ "$(age "$state/ok")" -ge 86400 ]; then
            (alone once) || true
        elif [ "$(age "$state/pruned")" -ge 90000 ]; then
            # 上一次备份成了、清理没成（多半是旧锁还没过期）。
            (alone prune) || true
        fi
        if [ -f "$state/ok" ] && [ "$(age "$state/drilled")" -ge 604800 ]; then (alone drill) || true; fi
        sleep 3600 & wait $!
    done
}

case "${1:-run}" in
    run) run ;;
    once) configured || { echo "没有配置备份" >&2; exit 1; }; alone once ;;
    keep) configured || { echo "没有配置备份" >&2; exit 1; }; alone once keep ;;
    drill) configured || { echo "没有配置备份" >&2; exit 1; }; alone drill ;;
    health) health ;;
    *) echo "用法：backup run|once|keep|drill|health" >&2; exit 2 ;;
esac
