# Sourced by the shell tools: finding data in the repository or in the
# validation folder (BEAGLE_PRIVATE, see internal/testfix).

# data PATH: PATH when it exists, else its place under the validation
# folder's owner/ or autodesk/ when it is there, else PATH.
data() {
	if [ ! -e "$1" ] && [ -n "$BEAGLE_PRIVATE" ]; then
		for _r in owner autodesk; do
			[ -e "$BEAGLE_PRIVATE/$_r/$1" ] && { echo "$BEAGLE_PRIVATE/$_r/$1"; return; }
		done
	fi
	echo "$1"
}

# names DIR: the names of the entries of DIR in all of them.
names() {
	for _d in "$1" ${BEAGLE_PRIVATE:+"$BEAGLE_PRIVATE/owner/$1" "$BEAGLE_PRIVATE/autodesk/$1"}; do
		ls "$_d" 2>/dev/null
	done | sort -u
}
