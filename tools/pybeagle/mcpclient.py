"""A small client for Beagle's MCP server (beaglecon mcp, docs/mcp.md).

It starts bin/beaglecon.exe mcp and calls its tools, as an MCP client
does. Python 3.8 or later, standard library only.

    import sys
    sys.path.insert(0, "tools/pybeagle")
    from mcpclient import Beagle

    with Beagle(root=r"C:\\work") as b:
        b.call("open", path="led.sch", create=True)
        hits = b.call("search_library", query="555")
        ...

call() returns the tool's result (a dict). A tool failure raises
ToolError, with the error, hint and output the server gave; use
try_call() to get (result, is_error) instead. render() returns the
result and the PNG's bytes.

From a shell, one session reading tool calls as JSON lines:

    python tools/pybeagle/mcpclient.py -root C:\\work < calls.jsonl

each line {"tool": "open", "args": {...}}; each result is printed as a
JSON line.
"""
import base64
import json
import os
import subprocess
import sys

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
EXE = os.environ.get("BEAGLECON_EXE") or os.path.join(REPO, "bin", "beaglecon.exe")


class ToolError(Exception):
    """A tool's failure (isError): .result has error, hint, output."""

    def __init__(self, tool, result):
        self.tool = tool
        self.result = result
        msg = "%s: %s" % (tool, result.get("error"))
        if result.get("hint"):
            msg += " (hint: %s)" % result["hint"]
        Exception.__init__(self, msg)


class ProtocolError(Exception):
    """A JSON-RPC error: a bad request, an unknown tool or argument."""


class Beagle(object):
    """A running beaglecon mcp."""

    def __init__(self, root=None, libs=(), settings=None, exe=EXE, stderr=None):
        args = [exe, "mcp"]
        for r in ([root] if isinstance(root, str) else (root or [])):
            args += ["-root", r]
        for l in libs:
            args += ["-lib", l]
        if settings is not None:
            args += ["-U", settings]
        self.proc = subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=stderr if stderr is not None else subprocess.DEVNULL,
                                     cwd=(root if isinstance(root, str) else None))
        self.id = 0
        self.info = self.request("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                                "clientInfo": {"name": "mcpclient.py", "version": "1"}})
        self.notify("notifications/initialized")

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.close()

    def close(self):
        if self.proc.poll() is None:
            self.proc.stdin.close()
            try:
                self.proc.wait(30)
            except subprocess.TimeoutExpired:
                self.proc.kill()

    def _send(self, msg):
        self.proc.stdin.write((json.dumps(msg) + "\n").encode("utf-8"))
        self.proc.stdin.flush()

    def notify(self, method, params=None):
        m = {"jsonrpc": "2.0", "method": method}
        if params is not None:
            m["params"] = params
        self._send(m)

    def request(self, method, params=None):
        self.id += 1
        m = {"jsonrpc": "2.0", "id": self.id, "method": method}
        if params is not None:
            m["params"] = params
        self._send(m)
        line = self.proc.stdout.readline()
        if not line:
            raise ProtocolError("the server stopped (exit %s)" % self.proc.poll())
        r = json.loads(line)
        if r.get("id") != self.id:
            raise ProtocolError("reply to %r, expected %r: %r" % (r.get("id"), self.id, r))
        if "error" in r:
            raise ProtocolError(r["error"].get("message"))
        return r["result"]

    def tools(self):
        return self.request("tools/list")["tools"]

    def raw_call(self, tool, args):
        """The tools/call result as the server sent it."""
        return self.request("tools/call", {"name": tool, "arguments": args})

    def try_call(self, tool, /, **args):
        """(result, is_error)."""
        r = self.raw_call(tool, args)
        return json.loads(r["content"][0]["text"]), bool(r.get("isError"))

    def call(self, tool, /, **args):
        res, err = self.try_call(tool, **args)
        if err:
            raise ToolError(tool, res)
        return res

    def render(self, **args):
        """(result, png bytes)."""
        r = self.raw_call("render", args)
        res = json.loads(r["content"][0]["text"])
        if r.get("isError"):
            raise ToolError("render", res)
        return res, base64.b64decode(r["content"][1]["data"])

    def autoroute(self, path, timeout=600, **args):
        """Calls autoroute until it is done; returns the last result."""
        import time
        end = time.time() + timeout
        while True:
            r = self.call("autoroute", path=path, **args)
            if not r.get("running"):
                return r
            if time.time() > end:
                self.call("autoroute", path=path, cancel=True)
                raise ToolError("autoroute", {"error": "timed out after %ds" % timeout})


def main():
    import argparse
    ap = argparse.ArgumentParser(description="Run tool calls (JSON lines on stdin) in one beaglecon mcp session.")
    ap.add_argument("-root", action="append")
    ap.add_argument("-lib", action="append", default=[])
    ap.add_argument("-U", dest="settings")
    a = ap.parse_args()
    with Beagle(root=a.root, libs=a.lib, settings=a.settings) as b:
        for line in sys.stdin:
            line = line.strip()
            if not line:
                continue
            c = json.loads(line)
            try:
                res, err = b.try_call(c["tool"], **c.get("args", {}))
                print(json.dumps({"tool": c["tool"], "isError": err, "result": res}))
            except ProtocolError as e:
                print(json.dumps({"tool": c["tool"], "protocolError": str(e)}))
            sys.stdout.flush()


if __name__ == "__main__":
    main()
