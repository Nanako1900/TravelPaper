#!/bin/sh
# 真的备份、毁掉、恢复一遍。要 Docker；用本机目录当备份仓库，不连任何外部存储。
#   ops/backup/test.sh
set -eu
cd "$(dirname "$0")/../.."
id="tpbackup-$$"
cleanup() {
    docker rm -f "$id-db" "$id-new" "$id-both" > /dev/null 2>&1 || true
    docker volume rm "$id-data" "$id-repo" "$id-state" > /dev/null 2>&1 || true
    docker network rm "$id" > /dev/null 2>&1 || true
    docker image rm "$id" > /dev/null 2>&1 || true
}
trap cleanup EXIT
fail() { echo "不对：$*" >&2; exit 1; }

docker build -q -t "$id" ops/backup > /dev/null
docker network create "$id" > /dev/null
for v in data repo state; do docker volume create "$id-$v" > /dev/null; done

database() {
    docker run -d --name "$1" --network "$id" -e POSTGRES_USER=travelpaper -e POSTGRES_PASSWORD=x \
        -e POSTGRES_DB=travelpaper postgres:16-alpine > /dev/null
    for _ in $(seq 1 60); do
        docker exec "$1" psql -h 127.0.0.1 -U travelpaper -c 'select 1' > /dev/null 2>&1 && return 0
        sleep 1
    done
    fail "数据库没起来"
}
sql() { docker exec -i "$1" psql -qAt -v ON_ERROR_STOP=1 -U travelpaper; }
tool() {
    ${RUN:-docker run --rm} --network "$id" -v "$id-data:/data" -v "$id-repo:/repo" -v "$id-state:/var/lib/backup" \
        -e PGHOST="$id-db" -e PGUSER=travelpaper -e PGPASSWORD=x -e PGDATABASE=travelpaper \
        -e RESTIC_REPOSITORY="${REPO-/repo}" -e RESTIC_PASSWORD="${PASS-correct}" "$@"
}
in_data() { docker run --rm -i -v "$id-data:/data" --entrypoint sh "$id" -c "$1"; }

database "$id-db"
for f in backend/migrations/*.up.sql; do sql "$id-db" < "$f" > /dev/null || fail "迁移 $f"; done
photo=11111111-1111-4111-8111-111111111111
book=22222222-2222-4222-8222-222222222222
file=33333333-3333-4333-8333-333333333333
root=/data/.local/attachments
sql "$id-db" <<SQL
INSERT INTO tp_entities (book_id, kind, entity_key, version, data, created_at, updated_at, updated_by_member_id)
VALUES ('$book', 'book', '$book', 1, '{"title": "示例之旅"}', now(), now(), '$book');
-- 反馈的表结构要保留，所有行都不能进入备份。
INSERT INTO tp_users (id,provider,subject,display_name) VALUES ('$book','dev','example','示例同行人');
INSERT INTO tp_feedback (id,user_id,payload,status,created_at,updated_at,status_at,draft)
VALUES ('$photo','$book','{"text":"示例之旅"}','received',now(),now(),now(),'待审');
INSERT INTO tp_feedback_images VALUES ('$photo','image/jpeg','sample');
WITH event AS (
    INSERT INTO tp_feedback_events (feedback_id,occurred_at,actor,kind,new_status,visible)
    VALUES ('$photo',now(),'submitter','submit','received',true) RETURNING feedback_id,seq
)
INSERT INTO tp_feedback_replies SELECT feedback_id,seq,NULL,'示例之旅' FROM event;
INSERT INTO tp_feedback_keys VALUES (repeat('a',32)::bytea,'$photo',repeat('b',32)::bytea,now());
INSERT INTO tp_feedback_rate VALUES ('$book',now());
INSERT INTO tp_feedback_withdrawn VALUES ('$file',now());
INSERT INTO album_photos (id, book_id, uploaded_by_member_id, uploaded_by_user_id, filename, size, sha256,
    state, received_at, completed_at, updated_by_member_id)
VALUES ('$photo', '$book', '$book', '$book', '雾川.jpg', 6, repeat('a', 64), 'ready', now(), now(), '$book');
-- 只要大小和对象编号，其余的检查和这里无关。
ALTER TABLE tp_attachments DROP CONSTRAINT tp_attachments_object, DROP CONSTRAINT tp_attachments_role;
INSERT INTO tp_entities (book_id, kind, entity_key, version, data, created_at, updated_at, updated_by_member_id)
VALUES ('$book', 'attachment', '$file', 1, '{"_object": "$file", "size": 4}', now(), now(), '$book');
SQL
in_data "mkdir -p $root && printf 凭证凭证 > $root/$file"
in_data "mkdir -p $root/album/$book/$photo && printf 雾川 > $root/album/$book/$photo/original"

echo "== 没配置时什么也不做，也算健康"
(REPO='' PASS='' && tool "$id" health > /dev/null) || fail "没配置时不健康"
if (REPO='' PASS='' && tool "$id" once 2> /dev/null); then fail "没配置也说备份了"; fi

echo "== 备份和演练"
if tool "$id" health > /dev/null; then fail "还没备份就健康"; fi
tool "$id" once || fail "备份"
tool "$id" drill | tee /dev/stderr | grep -q "1 本旅书、2 个文件" || fail "演练"
tool "$id" health > /dev/null || fail "备份后不健康"

echo "== 密码不对：不成功，也不另建仓库"
if (PASS=wrong && tool "$id" once); then fail "密码不对也成功了"; fi

echo "== 少了文件、文件不完整，演练要发现"
original=$root/album/$book/$photo/original
# broken <改坏的命令> <改回来的命令>
broken() {
    in_data "cp $original /data/kept-photo; cp $root/$file /data/kept-file; touch $root/album/$book/$photo/thumb; $1"
    tool "$id" once > /dev/null
    if tool "$id" drill; then fail "没发现：$1"; fi
    in_data "mv /data/kept-photo $original; mv /data/kept-file $root/$file"
}
broken "rm $original"
broken "printf '' > $original"
broken "printf 雾川雾川 > $original"
broken "rm $root/$file"
broken "printf x > $root/$file"
broken "rm -r $root; mkdir -p $root/album/$book/$photo"
tool "$id" once > /dev/null
tool "$id" drill > /dev/null || fail "改回来以后不通过"

snapshots() { tool --entrypoint sh "$id" -c "restic snapshots --json $1 | jq length"; }

echo "== 手动留的那一份，之后的备份不会清掉"
tool "$id" keep > /dev/null
tool "$id" once > /dev/null
tool "$id" once > /dev/null
[ "$(snapshots '--tag keep')" = 1 ] || fail "手动备份被清掉了"
# 手动的一份、最早的一份（restic 总会留着）、今天最后的一份。
[ "$(snapshots '')" -le 3 ] || fail "同一天的自动备份没有清理"

echo "== 上一次中途被停掉，留下的锁不会一直挡着"
tool --entrypoint sh "$id" -c '
    (sleep 5 | restic backup --stdin --host stuck > /dev/null 2>&1 & echo $! > /tmp/p; sleep 3; pkill -9 restic) || true'
[ "$(tool --entrypoint sh "$id" -c 'restic list locks --no-lock 2> /dev/null | wc -l')" -ge 1 ] || fail "没造出锁"
# 锁要过半小时才算过期，这里等不了：验证刚被停掉时备份照样成功，只是清理往后推。
tool "$id" once | tee /dev/stderr | grep -q "备份完成" || fail "有旧锁时备份不成"
tool --entrypoint sh "$id" -c 'restic unlock --remove-all > /dev/null 2>&1'
tool "$id" once > /dev/null

echo "== 备份成了、清理没成，不等第二天就补上"
tool --entrypoint sh "$id" -c '
    rm /var/lib/backup/pruned
    backup health || exit 1
    timeout 20 backup run
    [ -f /var/lib/backup/pruned ]' > /dev/null || fail "没有补上清理"

echo "== 两次同时跑，每一份里都有数据库"
(RUN="docker run -d" && tool --name "$id-both" --entrypoint sh "$id" -ec '
    backup keep & a=$!; backup keep & b=$!; wait $a; wait $b') > /dev/null
[ "$(docker wait "$id-both")" = 0 ] || { docker logs "$id-both"; fail "同时跑出错"; }
docker rm "$id-both" > /dev/null
[ "$(snapshots '--tag keep')" = 3 ] || fail "同时跑少了一份"
tool --entrypoint sh "$id" -ec '
    for s in $(restic snapshots --json | jq -r ".[].id"); do
        restic dump "$s" /var/lib/backup/db.dump | pg_restore --list > /dev/null
    done' || fail "有一份里没有完整的数据库"

echo "== 恢复会出错的备份，演练要发现"
sql "$id-db" <<SQL
SET session_replication_role = replica;
UPDATE album_photos SET book_id = '$photo';
SQL
tool "$id" once > /dev/null
if tool "$id" drill; then fail "恢复出错也通过"; fi
echo "UPDATE album_photos SET book_id = '$book'" | sql "$id-db"
tool "$id" once > /dev/null

echo "== 毁掉，再从备份恢复"
docker rm -f "$id-db" > /dev/null
in_data "rm -rf /data/.local"
database "$id-new"
tool --entrypoint sh "$id" -ec "
    restic restore latest --tag travelpaper --target / > /dev/null
    PGHOST=$id-new pg_restore --exit-on-error --no-owner --no-acl -d travelpaper /var/lib/backup/db.dump"
[ "$(echo "SELECT filename FROM album_photos WHERE id = '$photo'" | sql "$id-new")" = 雾川.jpg ] || fail "数据库没恢复"
[ "$(in_data "cat /data/.local/attachments/album/$book/$photo/original")" = 雾川 ] || fail "文件没恢复"
for table in tp_feedback tp_feedback_images tp_feedback_events tp_feedback_replies tp_feedback_keys tp_feedback_rate tp_feedback_withdrawn; do
    [ "$(echo "SELECT count(*) FROM $table" | sql "$id-new")" = 0 ] || fail "恢复后 $table 不为空或表结构丢失"
done
echo "全部通过"
