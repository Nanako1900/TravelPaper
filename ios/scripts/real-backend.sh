#!/bin/sh
# 用真的后端（不是假数据后端）走一遍 App。在任意目录运行：
#   ios/scripts/real-backend.sh                起后端、跑 RealBackend* 单元测试、收拾干净
#   ios/scripts/real-backend.sh serve          起后端，一直开着（手动在模拟器里看），Ctrl-C 收拾干净
#   ios/scripts/real-backend.sh run <命令…>    起后端，跑这条命令（环境里有地址），收拾干净
# 需要：Go、Docker、Node、Xcode。数据都是新的：自己的 Postgres 容器（名字 TP_REAL_NAME，默认 tp-ios-walk）、
# 自己的端口（只监听 127.0.0.1）、示例之旅。文件只写在 ios/build/real-backend/（不进仓库），后端目录里什么也不写。
set -eu
cd "$(dirname "$0")/.."
ios=$(pwd)
work="$ios/build/real-backend"
name=${TP_REAL_NAME:-tp-ios-walk}
mode=${1:-test}
[ $# -gt 0 ] && shift

if docker container inspect "$name" > /dev/null 2>&1; then
    echo "已经有一个叫 $name 的容器：可能还有一次在跑。确认没用了再删，或者用 TP_REAL_NAME 换个名字。" >&2
    exit 1
fi
umask 077
mkdir -p "$work"
data=$(mktemp -d "$work/run.XXXXXX")
server='' proxy='' started=''
cleanup() {
    set +e
    trap - EXIT INT TERM HUP
    [ -n "$proxy" ] && kill "$proxy" 2> /dev/null
    [ -n "$server" ] && kill "$server" 2> /dev/null && wait "$server" 2> /dev/null
    [ -n "$started" ] && docker rm -f -v "$name" > /dev/null 2>&1
    cp "$data/server.log" "$work/server.log" 2> /dev/null
    rm -rf "$data"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

free_port() {
    node -e 'const s=require("net").createServer();s.listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})'
}

echo "== 编译后端"
(cd ../backend && nice -n 15 go build -p 2 -o "$work/travelpaper" ./cmd/travelpaper)

echo "== 数据库"
password=$(openssl rand -hex 16)
printf 'POSTGRES_DB=travelpaper\nPOSTGRES_USER=travelpaper\nPOSTGRES_PASSWORD=%s\n' "$password" > "$data/db.env"
started=1
docker run -d --name "$name" --env-file "$data/db.env" -p 127.0.0.1::5432 postgres:16-alpine > /dev/null
db_port=$(docker port "$name" 5432/tcp | head -1 | sed 's/.*://')
i=0
# 用 TCP 问：初始化时那个临时的服务只开本地套接字。
until docker exec "$name" pg_isready -q -h 127.0.0.1 -U travelpaper -d travelpaper; do
    i=$((i + 1))
    [ $i -gt 60 ] && { echo "数据库没有起来" >&2; exit 1; }
    sleep 1
done

api_port=${TP_REAL_API_PORT:-$(free_port)}
proxy_port=${TP_REAL_PORT:-$(free_port)}
url="http://127.0.0.1:$proxy_port"

# 后端只读环境变量。只给它自己的这几个，不带进来别的配置。总在子 shell 里调（exec：杀掉的就是它自己）。
backend() {
    exec env -i PATH="$PATH" HOME="$HOME" ENVIRONMENT=development AUTH_MODE=dev SESSION_SECRET="$secret" \
        PUBLIC_URL="$url" LISTEN_ADDR="127.0.0.1:$api_port" ATTACHMENT_STORAGE=local ATTACHMENT_DIR="$data/attachments" \
        DATABASE_URL="postgres://travelpaper:$password@127.0.0.1:$db_port/travelpaper?sslmode=disable" \
        "$work/travelpaper" "$@"
}
secret=$(openssl rand -hex 32)
cd "$data"
echo "== 迁移和示例之旅"
(backend migrate up) 2> setup.log || { cat setup.log >&2; exit 1; }
(backend seed) 2>> setup.log || { cat setup.log >&2; exit 1; }

echo "== 后端和代理"
backend > server.log 2>&1 &
server=$!
node "$ios/Tools/RealBackend/proxy.mjs" --port "$proxy_port" --target "http://127.0.0.1:$api_port" > proxy.log 2>&1 &
proxy=$!
i=0
until curl -sf "$url/api/v1/readyz" > /dev/null; do
    i=$((i + 1))
    [ $i -gt 30 ] && { echo "后端没有起来：" >&2; cat server.log >&2; exit 1; }
    sleep 1
done
echo "$url"
cd "$ios"

# 以 TEST_RUNNER_ 开头的变量由 xcodebuild 传给测试进程；没有它时这几组测试不跑。
export TEST_RUNNER_TP_REAL_URL="$url" TP_REAL_URL="$url"
case $mode in
    serve) wait "$server" ;;
    run) "$@" ;;
    test)
        scripts/build.sh test -only-testing:TravelPaperTests/RealBackendReadingTests \
            -only-testing:TravelPaperTests/RealBackendWritingTests -only-testing:TravelPaperTests/RealBackendSafetyTests ;;
    *) echo "不认识：$mode" >&2; exit 2 ;;
esac
