# Source this before building:   source ./env.sh
#
# The GUI (cmd/beagle) uses cgo and needs a 64-bit GCC: on Windows a
# mingw-w64 one such as WinLibs' (winget install
# BrechtSanders.WinLibs.POSIX.UCRT). Go itself must be on PATH.
#
# MINGW_BIN names the folder of that gcc, when it is not the first gcc on
# PATH (with an old 32-bit one ahead of it, say). Set it in the environment
# or in env.local.sh beside this file, which git ignores and which may hold
# anything else of this machine's (BEAGLE_PRIVATE, PYTHON):
#
#     export MINGW_BIN="/c/path/to/mingw64/bin"
#
# CC and CXX are kept when they are set.
_env="$(dirname "${BASH_SOURCE:-$0}")/env.local.sh"
[ -f "$_env" ] || _env=./env.local.sh
[ -f "$_env" ] && . "$_env"
unset _env
if [ -n "$MINGW_BIN" ]; then
	export PATH="$MINGW_BIN:$PATH"
fi
export CGO_ENABLED=1
export CC="${CC:-gcc}"
export CXX="${CXX:-g++}"
command -v "$CC" >/dev/null 2>&1 || echo "env.sh: no $CC found: set MINGW_BIN or CC (see env.sh)" >&2
