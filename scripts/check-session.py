"""Exercise cancellation, abrupt exit, durable replay and optional idle resumption."""
from pathlib import Path
import argparse
import json
import subprocess
import sys
import tempfile
import time

cli = argparse.ArgumentParser()
cli.add_argument("--idle", type=int, default=0, help="Seconds to keep one MCP session idle before resuming")
args = cli.parse_args()
binary = Path("dist/creative.exe" if sys.platform == "win32" else "dist/creative").resolve()


def send(server, method, params, notification=False):
    request = {"jsonrpc":"2.0","method":method,"params":params}
    if not notification:
        request["id"] = 1
    server.stdin.write(json.dumps(request)+"\n")
    server.stdin.flush()
    if not notification:
        return json.loads(server.stdout.readline())["result"]


def call(server, name, **arguments):
    result = send(server, "tools/call", {"name":name,"arguments":arguments})
    assert not result.get("isError"), result
    return json.loads(result["content"][0]["text"])


def open_session(root):
    p = subprocess.Popen([str(binary),"serve","--input",str(root/"scenes"),"--work",str(root/"work")],
                         text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    send(p,"initialize",{"protocolVersion":"2025-06-18"})
    send(p,"notifications/initialized",{},True)
    return p


with tempfile.TemporaryDirectory() as folder:
    demo = Path(folder) / "demo"
    subprocess.run([str(binary),"demo","--out",str(demo)], check=True, stdout=subprocess.DEVNULL)
    with open_session(demo) as first:
        assert call(first,"photo_cull_start",id="cut",top=3)["state"]=="running"
        # Interrupt only this synthetic child process after its intent is written.
        first.kill()
        first.wait(timeout=5)
    assert (demo/"work/job-cut/intent.json").is_file()
    with open_session(demo) as second:
        assert call(second,"job_status",id="cut")["state"]=="in_flight_or_unknown"
        assert call(second,"photo_cull_start",id="cut",top=3)["state"]=="in_flight_or_unknown"
        assert not (demo/"work/job-cut/result.json").exists()
        assert call(second,"photo_cull_start",id="cancel",top=4)["state"]=="running"
        call(second,"photo_cull_cancel",id="cancel")
        for _ in range(100):
            state=call(second,"job_status",id="cancel")["state"]
            if state!="running":
                break
            time.sleep(0.05)
        assert state=="cancelled",state
        original=call(second,"photo_list",source="demo",limit=2)
        print("Crash replay, background cancellation and saved manifest OK",flush=True)
        if args.idle>0:
            time.sleep(args.idle)
        assert send(second,"ping",{})=={}
        assert call(second,"photo_list",source="demo",limit=2)==original
        assert call(second,"photo_cull",id="demo",top=6)["result"]["evidence"]["revision"]==original["revision"]
        second.stdin.close()
        assert second.wait(timeout=10)==0
        print(f"Resumed after {args.idle} seconds and reused the same revision",flush=True)
