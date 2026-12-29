"""The Eagle settings file the harness runs with (eaglerun.SettingsFile;
objects.py says where it is) and the one it starts from."""
import os
import shutil

import objects  # noqa: F401  (sets BEAGLE_EAGLE_SETTINGS_DIR)


def settings_file():
    return os.path.join(os.environ["BEAGLE_EAGLE_SETTINGS_DIR"], "eaglerc")


def pristine():
    """eaglerc.pristine beside it: a complete eaglerc of Eagle 9.6.1 that
    captures start from. The folders it names show in some of them."""
    p = settings_file() + ".pristine"
    if not os.path.exists(p):
        raise SystemExit("no " + p + ": an eaglerc of Eagle 9.6.1 to start from")
    return p


def reset():
    """The settings file as eaglerc.pristine again."""
    shutil.copy(pristine(), settings_file())
