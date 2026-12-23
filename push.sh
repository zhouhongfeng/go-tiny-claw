#!/usr/bin/env bash
set -euo pipefail

# ===== 配置区 =====
REMOTE_HOST="${REMOTE_HOST:-root@124.221.181.93}"
REMOTE_PORT="${REMOTE_PORT:-22}"
DEFAULT_REMOTE_DIR="/tmp/maple"
# ==================

usage() {
  cat <<EOF
用法: $(basename "$0") <本地文件或目录> [远程目录]

  本地文件或目录   要上传的路径
  远程目录         不传则默认 ${DEFAULT_REMOTE_DIR}

示例:
  $(basename "$0") build.sh
  $(basename "$0") build.sh /tmp/other
  $(basename "$0") dist                 # 传整个目录（自动加 -r）
  REMOTE_PORT=2222 $(basename "$0") build.sh
EOF
}

die() { echo "错误: $*" >&2; exit 1; }

[[ $# -lt 1 ]] && { usage; exit 1; }
[[ "$1" == "-h" || "$1" == "--help" ]] && { usage; exit 0; }
[[ $# -gt 2 ]] && { usage; die "参数过多"; }

LOCAL="$1"
REMOTE_DIR="${2:-$DEFAULT_REMOTE_DIR}"

[[ -e "$LOCAL" ]] || die "本地路径不存在: $LOCAL"

# 组装 scp 参数
SCP_OPTS=(-P "$REMOTE_PORT" -p)
[[ -d "$LOCAL" ]] && SCP_OPTS+=(-r)

# 先保证远程目录存在
echo "→ 准备远程目录: $REMOTE_DIR"
ssh -p "$REMOTE_PORT" "$REMOTE_HOST" "mkdir -p '$REMOTE_DIR'" \
  || die "连接远程主机或创建目录失败"

echo "→ 上传: $LOCAL -> ${REMOTE_HOST}:${REMOTE_DIR}/"
scp "${SCP_OPTS[@]}" "$LOCAL" "${REMOTE_HOST}:${REMOTE_DIR}/"

echo "✓ 上传完成"
