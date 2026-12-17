"""Exercise the complete MCP → Go → MCP process chain against a synthetic timeline."""
import json
import pathlib
import subprocess
import sys
import tempfile

if len(sys.argv) > 1 and sys.argv[1] == "fake":
    timeline = pathlib.Path(sys.argv[2])
    for line in sys.stdin:
        q = json.loads(line)
        if "id" not in q:
            continue
        method = q["method"]
        state = json.loads(timeline.read_text())
        if method == "initialize":
            result = {"protocolVersion": "2025-06-18", "capabilities": {"tools": {}},
                      "serverInfo": {"name": "mock", "version": "1"}}
        elif method == "tools/list":
            result = {"tools": [{"name": "timeline"}, {"name": "timeline_item"}]}
        else:
            assert method == "tools/call"
            tool = q["params"]["name"]
            a = q["params"]["arguments"]
            op = a["action"]
            params = a["params"]
            if tool == "timeline" and op == "get_current":
                data = {"id": "t1", "name": "test", "start_frame": 90000, "end_frame": 91000}
            elif tool == "timeline" and op == "get_items":
                assert params == {"index": 1, "timeline_id": "t1", "track_type": "video"}
                data = {"items": [{"id": "c1", "name": "test", "kind": "clip", "start": 90010,
                                   "end": 90110, "duration": 100}]}
            else:
                assert tool == "timeline_item"
                assert params["timeline_id"] == "t1" and params["timeline_item_id"] == "c1"
                if op == "get_fades":
                    data = {"fades": state["fades"]}
                else:
                    assert op == "set_fades" and params["options"]["FadeOut"] == 4
                    state["writes"] += 1
                    state["fades"] = params["options"]
                    timeline.write_text(json.dumps(state))
                    if state["drop"]:
                        sys.exit(0)  # Applied, but the client did not receive confirmation.
                    data = {"success": True}
            result = {"content": [{"type": "text", "text": json.dumps(data)}]}
        print(json.dumps({"jsonrpc": "2.0", "id": q["id"], "result": result}), flush=True)
    sys.exit(0)


def run(root, writes):
    binary = "dist/creative.exe" if sys.platform == "win32" else "dist/creative"
    state = root / "fake.json"
    args = [binary, "serve", "--work", str(root / "work"), "--resolve"]
    if writes:
        args.extend(["--resolve-edit", "t1"])
    args.extend(["--", sys.executable, str(pathlib.Path(__file__).resolve()), "fake", str(state)])
    with subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as server:
        def rpc(method, params, notification=False):
            body = {"jsonrpc": "2.0", "method": method, "params": params}
            if not notification:
                body["id"] = 1
            server.stdin.write(json.dumps(body) + "\n")
            server.stdin.flush()
            if not notification:
                return json.loads(server.stdout.readline())["result"]

        def call(name, expect_error=False, **kw):
            result = rpc("tools/call", {"name": name, "arguments": kw})
            assert bool(result.get("isError")) == expect_error, result
            if not expect_error:
                return json.loads(result["content"][0]["text"])

        rpc("initialize", {"protocolVersion": "2025-06-18"})
        rpc("notifications/initialized", {}, True)
        tools = {t["name"] for t in rpc("tools/list", {})["tools"]}
        assert ("resolve_set_fade_in" in tools) == writes
        assert "resolve_frame" not in tools and "photo_cull" not in tools
        target = dict(timeline="t1", track=1, item="c1")
        before = call("resolve_fades", **target)
        assert before["fade_in"] == 1
        if writes:
            edit = dict(id="write", revision=before["revision"], frames=8, **target)
            call("resolve_set_fade_in", True, **{**edit, "timeline": "t2"})
            result = call("resolve_set_fade_in", **edit)
            assert result["state"] == "verified"
            assert call("resolve_set_fade_in", **edit) == result
            call("resolve_set_fade_in", True, **{**edit, "id": "stale"})
            after = call("resolve_fades", **target)
            assert after["fade_in"] == 8
            s = json.loads(state.read_text())
            assert s["writes"] == 1
            s["drop"] = True
            state.write_text(json.dumps(s))
            edit.update(id="unknown", revision=after["revision"], frames=12)
            for _ in range(2):
                result = call("resolve_set_fade_in", **edit)
                assert result["state"] == "in_flight_or_unknown"
            assert call("resolve_fades", **target)["fade_in"] == 12
            assert json.loads(state.read_text())["writes"] == 2
        server.stdin.close()
        assert server.wait(timeout=10) == 0


with tempfile.TemporaryDirectory() as folder:
    root = pathlib.Path(folder)
    (root / "fake.json").write_text(json.dumps({"fades": {"FadeIn": 1, "FadeOut": 4}, "writes": 0, "drop": False}))
    run(root, False)
    run(root, True)
    print("Resolve subprocess chain, read-only default, stale refusal, lost ACK and deduplication OK")
