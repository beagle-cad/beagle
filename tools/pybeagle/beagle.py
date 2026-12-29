"""pybeagle: drive Beagle from Python through its automation API.

Beagle serves JSON requests, one per line, over TCP when started with
-api host:port (see cmd/beagle/api.go). This module starts Beagle (on a
hidden desktop by default, through tools/refharness, so nothing appears on
screen and the user's settings are untouched) and wraps the requests.

Works with Python 2.7 and 3; standard library only.

    from beagle import Beagle
    with Beagle.launch(["board.brd"]) as b:
        b.exec_("GRID MM; LINE (0 0) (10 0);")
        b.click(5, 5)
        b.screenshot("out.png")
"""

import json
import os
import socket
import subprocess
import tempfile
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))


class BeagleError(Exception):
    """A request Beagle answered with an error."""


class Beagle(object):
    """A connection to a running Beagle."""

    def __init__(self, port, proc=None, workdir=None, host="127.0.0.1"):
        self.proc = proc
        self.workdir = workdir
        self.host, self.port = host, port
        self._id = 0
        deadline = time.time() + 60
        while True:
            try:
                self.sock = socket.create_connection((host, port), timeout=5)
                break
            except socket.error:
                if time.time() > deadline or (proc is not None and proc.poll() is not None):
                    raise BeagleError("cannot connect to Beagle on port %d" % port)
                time.sleep(0.2)
        self.sock.settimeout(600)
        self._buf = b""

    @classmethod
    def launch(cls, files=(), exe=None, hidden=True, single=True, settings=None,
               libpath=None, commands=None, timeout=1800, extra=(), log=None,
               invisible=None):
        """Start Beagle with the API and connect.

        hidden: run on refharness's hidden desktop (no windows on screen).
        single: keep all windows inside the main one, which makes scripted
            mouse input reliable (with separate desktop windows imgui reads
            the real cursor).
        settings: settings file to use (default: a fresh one in a temporary
            directory, so the user's settings are never touched).
        libpath: library directories (a list).
        commands: commands to run in the first drawing after loading (-c).
        log: a file for Beagle's output, where crash traces go (default:
            beagle.log in the work directory).
        invisible: hide the main window (default: when hidden). Pass False
            to click the Control Panel's menus on the hidden desktop.
        """
        # BEAGLE_EXE: another build (bin/beagle.exe may be in use).
        exe = exe or os.environ.get("BEAGLE_EXE") or os.path.join(REPO, "bin", "beagle.exe")
        work = tempfile.mkdtemp(prefix="pybeagle")
        portfile = os.path.join(work, "port")
        args = [exe, "-api", "127.0.0.1:0", "-apiport", portfile, "-crashlog", os.path.join(work, "crash.txt")]
        if single:
            args.append("-single")
        if invisible is None:
            invisible = hidden
        if invisible:
            # An invisible window takes the injected mouse positions (a
            # visible one has its real cursor polled).
            args.append("-invisible")
        if libpath:
            args += ["-libpath", ";".join(libpath)]
        if commands:
            args += ["-c", commands]
        args += list(extra) + [os.path.abspath(f) for f in files]
        env = dict(os.environ)
        if not settings:
            # Fresh settings; PRINT starts with Print to File (PDF), never
            # with a system printer (Beagle starts with the system's
            # default printer, as Eagle; a test must not print on paper).
            settings = os.path.join(work, "beaglerc.json")
            with open(settings, "w") as fh:
                fh.write('{"Print": {"ToFile": true}}')
        env["BEAGLE_SETTINGS"] = settings
        if hidden:
            harness = os.path.join(REPO, "bin", "refharness.exe")
            args = [harness, "hidden", "-timeout", "%ds" % timeout, "--"] + args
        out = open(log or os.path.join(work, "beagle.log"), "w")
        proc = subprocess.Popen(args, env=env, cwd=work, stdout=out, stderr=subprocess.STDOUT)
        out.close()
        deadline = time.time() + 60
        while not os.path.exists(portfile) or os.path.getsize(portfile) == 0:
            if proc.poll() is not None or time.time() > deadline:
                # Not left running (it holds bin/beagle.exe and the
                # hidden desktop).
                if proc.poll() is None:
                    subprocess.run(["taskkill", "/T", "/F", "/PID", str(proc.pid)], capture_output=True)
                raise BeagleError("Beagle did not start (see %s)" % work)
            time.sleep(0.1)
        with open(portfile) as f:
            port = int(f.read().strip())
        return cls(port, proc, work)

    # --- protocol ------------------------------------------------------------

    def request(self, cmd, **fields):
        """Send one request and return its result (raises BeagleError)."""
        self._id += 1
        fields["cmd"] = cmd
        fields["id"] = self._id
        self.sock.sendall((json.dumps(fields) + "\n").encode("utf-8"))
        while b"\n" not in self._buf:
            try:
                chunk = self.sock.recv(1 << 16)
            except socket.error:
                chunk = b""
            if not chunk:
                raise BeagleError("Beagle closed the connection" + self._crash())
            self._buf += chunk
        line, self._buf = self._buf.split(b"\n", 1)
        resp = json.loads(line.decode("utf-8"))
        if not resp.get("ok"):
            raise BeagleError(resp.get("error", "error"))
        return resp.get("result")

    def _crash(self):
        """What Beagle left when it went away: its crash log or output."""
        if self.proc is not None:
            for _ in range(50):
                if self.proc.poll() is not None:
                    break
                time.sleep(0.1)
        if self.workdir:
            for n in ("crash.txt", "beagle.log"):
                p = os.path.join(self.workdir, n)
                if os.path.exists(p) and os.path.getsize(p) > 0:
                    with open(p) as f:
                        return ":\n" + f.read()[-6000:]
        return ""

    def close(self):
        try:
            self.request("quit")
        except Exception:
            pass
        try:
            self.sock.close()
        except Exception:
            pass
        if self.proc is not None:
            try:
                self.proc.wait(timeout=30) if hasattr(subprocess, "TimeoutExpired") else self.proc.wait()
            except Exception:
                self.proc.kill()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.close()

    # --- requests ------------------------------------------------------------

    def ping(self):
        return self.request("ping")

    def state(self):
        """Windows (title, kind, path, dirty, command, dialogs, ...), the
        buttons on screen and the frame number."""
        return self.request("state")

    def window(self, kind=None, number=None):
        """The state of one drawing window (by kind or number)."""
        for w in self.state()["windows"]:
            if (kind is None or w.get("kind") == kind) and (number is None or w["number"] == number):
                return w
        return None

    def open(self, path):
        return self.request("open", path=os.path.abspath(path))

    def exec_(self, text, window=0):
        """Run command text in a drawing as if typed (errors raise)."""
        return self.request("exec", text=text, window=window)

    def enter(self, text, window=0):
        """Type text in a drawing's command line and press Enter: a
        command that waits for no clicks gets its semicolon."""
        return self.request("enter", text=text, window=window)

    def wait(self, frames=1):
        return self.request("wait", frames=frames)

    def at(self, x, y, window=0):
        """Move the mouse to a point of the drawing (mm)."""
        return self.request("at", x=x, y=y, window=window)

    def click(self, x, y, button="l", mods=(), window=0):
        """Click at a point of the drawing (mm); mods: ctrl, shift, alt."""
        return self.request("click", x=x, y=y, button=button, mods=list(mods), window=window)

    def drag(self, x1, y1, x2, y2, button="l", mods=(), window=0):
        return self.request("drag", x=x1, y=y1, x2=x2, y2=y2, button=button, mods=list(mods), window=window)

    def front(self, window):
        """Bring a drawing window on screen and to the front (with -single,
        later windows start aside)."""
        return self.request("front", window=window)

    def native_drag(self, x1, y1, x2, y2, steps=4):
        """A real press at a screen point, moves, and the release at
        another."""
        self.native_click(x=x1, y=y1, button="move")
        self.wait(2)
        self.native_click(x=x1, y=y1, button="down")
        self.wait(2)
        for i in range(1, steps + 1):
            t = i / float(steps)
            self.native_click(x=x1 + (x2 - x1) * t, y=y1 + (y2 - y1) * t, button="move")
            self.wait(2)
        self.native_click(x=x2, y=y2, button="up")
        self.wait(2)

    def native_click(self, name=None, x=0, y=0, button="l"):
        """A real Windows click (button "l", "r" or "m") on a button (by name,
        see buttons) or a screen point, for the real window setup (launch
        with single=False)."""
        return self.request("native_click", name=name or "", x=x, y=y, button=button)

    def native_move(self, name=None, x=0, y=0):
        """A real Windows mouse move onto a button (by name) or a screen
        point."""
        return self.request("native_click", name=name or "", x=x, y=y, button="move")

    def native_close(self, title=""):
        """Click the X of a desktop window (by title; the main window when
        none is given)."""
        return self.request("native_close", name=title)

    def native_resize(self, title, dx, dy):
        """Make a desktop window (by title) dx by dy pixels bigger, as
        dragging its frame does."""
        return self.request("native_resize", name=title, x=dx, y=dy)

    def zorder(self):
        """Beagle's desktop windows, top first: title, hwnd, X, Y, W, H."""
        return self.request("zorder")

    def winfo(self, name=""):
        """Beagle's desktop windows as windows, top first: owner, topmost,
        active, focus, enabled, resizable, taskbar, client size (winfo.Info);
        with a title, also that window's smallest size (smallest_w, _h)."""
        return self.request("winfo", name=name)

    def to_screen(self, x, y, window=0):
        """A drawing point (mm) in screen pixels: x, y, inside (on the
        canvas) and scale (pixels per mm)."""
        return self.request("to_screen", x=x, y=y, window=window)

    def screen(self):
        """The screen's size: w, h (pixels)."""
        return self.request("screen")

    def buttons(self):
        """The buttons, combos ("combo:##layer"), menus ("menu:File") and
        items ("item:Save") drawn in the last frame: name, window (the imgui
        window's name) and screen rectangle (x, y, w, h). Name one of
        several by window: "menu:File@2 Board" (the window's title start)."""
        return self.request("buttons")

    def windows(self):
        """imgui's windows drawn in the last frame (dialogs, dropdowns,
        menus): name, x, y, w, h, popup, modal, menu, tooltip, focused, and
        the hwnd of the desktop window each is in."""
        return self.request("windows")

    def button(self, name):
        """Click a toolbar or palette button ("tb:GO", "MOVE") or a dialog
        button ("dlg:OK")."""
        return self.request("button", name=name)

    def key(self, name):
        """Press a key: esc, enter, delete or a letter."""
        return self.request("key", name=name)

    def type(self, text):
        return self.request("type", text=text)

    def events(self, verbs):
        """Raw input events (the verbs of beagle -events), a frame apart."""
        return self.request("events", events=list(verbs))

    def answer_file_dialog(self, path, title=""):
        """Answer the next Open / Save as file dialog (titled title, any if
        "") as a user would: type path as the file name and press the
        default button. The dialog is modal, so the click that opens it
        does not return until it is answered: this answers it from a second
        connection, in a thread started now (join it after the click)."""
        result = {}

        def run():
            other = Beagle(self.port, host=self.host)
            try:
                result["r"] = other.request("file_dialog", path=path, name=title)
            except BeagleError as e:
                result["error"] = str(e)
            finally:
                other.sock.close()

        t = threading.Thread(target=run, daemon=True)
        t.result = result
        t.start()
        return t

    def screenshot(self, path):
        """Save every window: path, path-N.png for window N. Returns the
        files written."""
        return self.request("screenshot", path=os.path.abspath(path))

    def canvas(self, path, window=0):
        """Save one drawing's canvas (the drawing alone, whatever covers
        its window)."""
        return self.request("canvas", path=os.path.abspath(path), window=window)

    def properties(self, name, window=0):
        """INFO's Properties of a named object: title, properties,
        attributes."""
        return self.request("properties", name=name, window=window)

    def pins(self, name, window=0):
        """The pins of a schematic part (all its gates on the sheet) or the
        pads of a board element: [{gate, name, x, y}] in mm."""
        return self.request("pins", name=name, window=window)

    def properties_at(self, x, y, window=0):
        """INFO's Properties of the object at a point (mm)."""
        return self.request("properties_at", x=x, y=y, window=window)

    def layers(self, window=0):
        return self.request("layers", window=window)

    def wait_until(self, predicate, timeout=600, poll=0.5):
        """Poll state() until predicate(state) is true."""
        deadline = time.time() + timeout
        while True:
            st = self.state()
            if predicate(st):
                return st
            if time.time() > deadline:
                raise BeagleError("timed out waiting")
            time.sleep(poll)
