#!/bin/sh
# 真的备份、毁掉、恢复一遍。要 Docker；用本机目录当备份仓库，不连任何外部存储。
#   ops/backup/test.sh
set -eu
cd "$(dirname "$0")/../.."
id="tpbackup-$$"
cleanup() {
    docker rm -f "$id-db" "$id-new" > /dev/null 2>&1 || true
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
    docker run --rm --network "$id" -v "$id-data:/data" -v "$id-repo:/repo" -v "$id-state:/var/lib/backup" \
        -e PGHOST="$id-db" -e PGUSER=travelpaper -e PGPASSWORD=x -e PGDATABASE=travelpaper \
        -e RESTIC_REPOSITORY="${REPO-/repo}" -e RESTIC_PASSWORD="${PASS-correct}" "$@"
}
in_data() { docker run --rm -i -v "$id-data:/data" --entrypoint sh "$id" -c "$1"; }

database "$id-db"
for f in backend/migrations/*.up.sql; do sql "$id-db" < "$f" > /dev/null || fail "迁移 $f"; done
photo=11111111-1111-4111-8111-111111111111
book=22222222-2222-4222-8222-222222222222
sql "$id-db" <<SQL
INSERT INTO tp_entities (book_id, kind, entity_key, version, data, created_at, updated_at, updated_by_member_id)
VALUES ('$book', 'book', '$book', 1, '{"title": "示例之旅"}', now(), now(), '$book');
INSERT INTO album_photos (id, book_id, uploaded_by_member_id, uploaded_by_user_id, filename, size, sha256,
    state, received_at, completed_at, updated_by_member_id)
VALUES ('$photo', '$book', '$book', '$book', '雾川.jpg', 5, repeat('a', 64), 'ready', now(), now(), '$book');
SQL
in_data "mkdir -p /data/.local/attachments/album/$book/$photo && printf 雾川 > /data/.local/attachments/album/$book/$photo/original"

echo "== 没配置时什么也不做，也算健康"
(REPO='' PASS='' && tool "$id" health > /dev/null) || fail "没配置时不健康"
if (REPO='' PASS='' && tool "$id" once 2> /dev/null); then fail "没配置也说备份了"; fi

echo "== 备份和演练"
if tool "$id" health > /dev/null; then fail "还没备份就健康"; fi
tool "$id" once || fail "备份"
tool "$id" drill | tee /dev/stderr | grep -q "1 本旅书、1 个文件" || fail "演练"
tool "$id" health > /dev/null || fail "备份后不健康"

echo "== 密码不对：不成功，也不另建仓库"
if (PASS=wrong && tool "$id" once); then fail "密码不对也成功了"; fi

echo "== 少了文件，演练要发现"
in_data "mv /data/.local/attachments/album/$book/$photo /data/kept"
tool "$id" once > /dev/null
if tool "$id" drill; then fail "少了文件也通过"; fi
in_data "mv /data/kept /data/.local/attachments/album/$book/$photo"
tool "$id" once > /dev/null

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
echo "全部通过"
