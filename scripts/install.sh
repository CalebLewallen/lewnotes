#!/bin/sh
# Install the lewnotes CLI from GitHub releases and optionally the agent skill.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --version v1.2.3 --agents claude,opencode
#
# Environment overrides:
#   LEWNOTES_VERSION        latest (default) or a release tag/version
#   LEWNOTES_INSTALL_DIR    ~/.local/bin (default)
#   LEWNOTES_SKILLS         comma-separated agents (skips the prompt)
#   LEWNOTES_NO_SKILLS=1    do not install the skill
#   LEWNOTES_DOWNLOAD_BASE  override the release download base URL
#   LEWNOTES_REPO           GitHub owner/repo (default caleblewallen/lewnotes)
set -eu

repo="${LEWNOTES_REPO:-caleblewallen/lewnotes}"
version="${LEWNOTES_VERSION:-latest}"
install_dir="${LEWNOTES_INSTALL_DIR:-${HOME}/.local/bin}"
agents="${LEWNOTES_SKILLS:-}"
install_skills="auto"
assume_yes=0
skill_failed=0
tmp_bin=""

usage() {
  cat <<'EOF'
Install the lewnotes CLI.

Options:
  --version VERSION     Install a specific release (e.g. v1.2.3). Default: latest.
  --bin-dir DIR         Install directory. Default: ~/.local/bin.
  --agents LIST         Install the agent skill for these agents without prompting.
                        Supported: claude, openai/codex, antigravity, freebuff,
                        opencode, pi, universal, aider, or all/none.
  --no-skills           Do not install the agent skill.
  --yes, -y             Do not prompt; install the skill for all common agents.
  -h, --help            Show this help.

Examples:
  curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh
  curl -fsSL .../install.sh | sh -s -- --version v1.2.3 --no-skills
  curl -fsSL .../install.sh | sh -s -- --agents claude,antigravity,opencode
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version)
      [ $# -ge 2 ] || { echo "lewnotes installer: --version needs a value" >&2; exit 2; }
      version="$2"
      shift 2
      ;;
    --version=*)
      version="${1#*=}"
      shift
      ;;
    --bin-dir|--install-dir)
      [ $# -ge 2 ] || { echo "lewnotes installer: $1 needs a value" >&2; exit 2; }
      install_dir="$2"
      shift 2
      ;;
    --bin-dir=*|--install-dir=*)
      install_dir="${1#*=}"
      shift
      ;;
    --agents|--skills)
      [ $# -ge 2 ] || { echo "lewnotes installer: $1 needs a value" >&2; exit 2; }
      agents="$2"
      shift 2
      ;;
    --agents=*|--skills=*)
      agents="${1#*=}"
      shift
      ;;
    --no-skills)
      install_skills="no"
      shift
      ;;
    --yes|-y)
      assume_yes=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "lewnotes installer: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "${LEWNOTES_NO_SKILLS:-}" in
  1|true|TRUE|yes|YES) install_skills="no" ;;
esac

if command -v curl >/dev/null 2>&1; then
  download() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
  download() { wget -qO "$2" "$1"; }
else
  echo "lewnotes installer: curl or wget is required" >&2
  exit 1
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  linux|darwin) ;;
  *)
    echo "lewnotes installer: unsupported OS '$os'. Download a release archive from https://github.com/${repo}/releases" >&2
    exit 1
    ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *)
    echo "lewnotes installer: unsupported architecture '$arch'. Download a release archive from https://github.com/${repo}/releases" >&2
    exit 1
    ;;
esac

if [ -n "${LEWNOTES_DOWNLOAD_BASE:-}" ]; then
  base="${LEWNOTES_DOWNLOAD_BASE%/}"
elif [ "$version" = "latest" ]; then
  base="https://github.com/${repo}/releases/latest/download"
else
  tag="v$(printf '%s' "$version" | sed 's/^v//')"
  base="https://github.com/${repo}/releases/download/${tag}"
fi

archive="lewnotes_${os}_${arch}.tar.gz"
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/lewnotes-install.XXXXXX")"
cleanup() {
  rm -rf "$tmpdir"
  if [ -n "$tmp_bin" ]; then
    rm -f "$tmp_bin"
  fi
}
trap cleanup 0 1 2 15

echo "Downloading lewnotes ${version} (${os}/${arch})..."
download "${base}/${archive}" "${tmpdir}/${archive}"
download "${base}/checksums.txt" "${tmpdir}/checksums.txt"

expected="$(awk -v file="$archive" '$2 == file || $2 == "*" file { print $1; exit }' "${tmpdir}/checksums.txt")"
if [ -z "$expected" ]; then
  echo "lewnotes installer: checksums.txt has no entry for ${archive}" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmpdir}/${archive}" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "${tmpdir}/${archive}" | awk '{ print $1 }')"
else
  echo "lewnotes installer: sha256sum or shasum is required to verify the download" >&2
  exit 1
fi
if [ "$actual" != "$expected" ]; then
  echo "lewnotes installer: checksum mismatch for ${archive}" >&2
  echo "  expected ${expected}" >&2
  echo "  got      ${actual}" >&2
  exit 1
fi

tar -xzf "${tmpdir}/${archive}" -C "$tmpdir"
if [ ! -f "${tmpdir}/lewnotes" ]; then
  echo "lewnotes installer: ${archive} did not contain a lewnotes binary" >&2
  exit 1
fi

mkdir -p "$install_dir"
if [ ! -w "$install_dir" ]; then
  echo "lewnotes installer: ${install_dir} is not writable; set LEWNOTES_INSTALL_DIR or --bin-dir" >&2
  exit 1
fi
tmp_bin="${install_dir}/.lewnotes.tmp.$$"
cp "${tmpdir}/lewnotes" "$tmp_bin"
chmod 0755 "$tmp_bin"
mv -f "$tmp_bin" "${install_dir}/lewnotes"
tmp_bin=""
install_bin="${install_dir}/lewnotes"
echo "Installed lewnotes to ${install_bin}"

if [ "$install_skills" = "auto" ] && [ -z "$agents" ]; then
  if [ "$assume_yes" = "1" ]; then
    agents="all"
  elif ( : </dev/tty ) 2>/dev/null; then
    printf '\nInstall the lewnotes-cli skill for which agents?\n'
    printf '  claude        ~/.claude/skills\n'
    printf '  openai/codex  ~/.agents/skills\n'
    printf '  antigravity   ~/.gemini/config/skills\n'
    printf '  freebuff      ~/.agents/skills\n'
    printf '  opencode      ~/.agents/skills\n'
    printf '  pi            ~/.agents/skills\n'
    printf 'Enter names or numbers, comma-separated (for example claude,opencode),\n'
    printf "'all', or leave blank to skip: "
    if ! IFS= read -r agents </dev/tty; then
      agents=""
    fi
    printf '\n'
  fi
fi

if [ "$install_skills" = "no" ]; then
  agents=""
fi

want_universal=0
want_claude=0
want_antigravity=0
want_aider=0
if [ -n "$agents" ]; then
  old_ifs="$IFS"
  IFS=', '
  for raw in $agents; do
    token="$(printf '%s' "$raw" | tr '[:upper:]' '[:lower:]')"
    case "$token" in
      "") ;;
      all) want_universal=1; want_claude=1; want_antigravity=1 ;;
      none) want_universal=0; want_claude=0; want_antigravity=0; want_aider=0 ;;
      claude|claude-code|1) want_claude=1 ;;
      antigravity|3) want_antigravity=1 ;;
      aiders) want_aider=1 ;;
      aider|aider-desk) want_aider=1 ;;
      universal|agents|openai|codex|freebuff|opencode|pi|gemini|gemini-cli|copilot|github-copilot|cursor|windsurf|amp|goose|zed|cline|kilo|roo|warp|droid|2|4|5|6)
        want_universal=1
        ;;
      *)
        IFS="$old_ifs"
        echo "lewnotes installer: unknown agent '${token}'. Supported: claude, openai/codex, antigravity, freebuff, opencode, pi, universal, aider, all, none." >&2
        exit 2
        ;;
    esac
  done
  IFS="$old_ifs"
fi

install_skill() {
  skill_dir="$1"
  skill_label="$2"
  if "$install_bin" skills install --dir "$skill_dir" >/dev/null; then
    echo "Installed lewnotes-cli skill for ${skill_label}: ${skill_dir}/lewnotes-cli/SKILL.md"
  else
    echo "lewnotes installer: could not install the skill in ${skill_dir}" >&2
    skill_failed=1
  fi
}

if [ "$want_universal" = "1" ]; then
  install_skill "${HOME}/.agents/skills" "OpenAI/Codex, Freebuff, OpenCode, Pi, and .agents-compatible agents"
fi
if [ "$want_claude" = "1" ]; then
  install_skill "${HOME}/.claude/skills" "Claude"
fi
if [ "$want_antigravity" = "1" ]; then
  install_skill "${HOME}/.gemini/config/skills" "Antigravity"
fi
if [ "$want_aider" = "1" ]; then
  install_skill "${HOME}/.aider-desk/skills" "Aider Desk"
fi

if [ "$install_skills" = "auto" ] && [ -z "$agents" ] && [ "$want_universal" = "0" ] && [ "$want_claude" = "0" ] && [ "$want_antigravity" = "0" ] && [ "$want_aider" = "0" ]; then
  echo "Skipped agent skill installation. Run 'lewnotes skills install --dir ~/.agents/skills' later if wanted."
fi

case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *) echo "Add ${install_dir} to your PATH: export PATH=\"${install_dir}:\$PATH\"" ;;
esac
echo "Next: lewnotes login https://notes.example.com"
echo "Shell completions: lewnotes completion bash|zsh|fish"

if [ "$skill_failed" != "0" ]; then
  exit 1
fi
