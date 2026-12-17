"""Optional interoperability test. Requires the Python MCP SDK, not part of runtime."""
from pathlib import Path
from tempfile import TemporaryDirectory
import asyncio
import json
import os
import subprocess
import sys

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client


async def main():
    binary = Path("dist/creative.exe" if sys.platform == "win32" else "dist/creative").resolve()
    with TemporaryDirectory() as folder:
        root = Path(folder) / "test"
        subprocess.run([str(binary), "demo", "--out", str(root)], check=True, stdout=subprocess.DEVNULL)
        args = ["serve", "--input", str(root / "scenes"), "--work", str(root / "work")]
        if "CREATIVE_TEST_VIDEO" in os.environ:
            args.extend(["--video", os.environ["CREATIVE_TEST_VIDEO"], "--ffmpeg", os.environ["CREATIVE_FFMPEG"]])
        server = StdioServerParameters(command=str(binary), args=args)
        async with stdio_client(server) as (reader, writer):
            async with ClientSession(reader, writer) as client:
                init = await client.initialize()
                tools = await client.list_tools()
                print(init.protocolVersion, [t.name for t in tools.tools])

                async def call(name, **kwargs):
                    response = await client.call_tool(name, arguments=kwargs)
                    assert not response.isError, response
                    return json.loads(response.content[0].text), response.content[1:]

                report, _ = await call("photo_cull_start", id="smoke", top=4)
                for _ in range(100):
                    if report["state"] != "running":
                        break
                    await asyncio.sleep(0.05)
                    report, _ = await call("job_status", id="smoke")
                assert report["state"] == "verified"
                index, _ = await call("photo_list", source="smoke")
                ids = [a["id"] for a in index["assets"] if a["pick"]]
                assert len(ids) == 4
                queue, _ = await call("photo_review_plan", source="smoke", budget=10, vision=True)
                assert 4 <= queue["used"] <= 10
                check, _ = await call("creative_observe", minimum=3, current=3,
                                      verdict="insufficient", can_improve=True, budget_ok=True)
                assert check == {"step":"observe", "observe":4}
                for name, args in [
                    ("photo_sheet", dict(source="smoke", ids=ids)),
                    ("photo_region", dict(source="smoke", asset=ids[0], x=20, y=10, w=120, h=90))
                ]:
                    _, imgs = await call(name, **args)
                    assert imgs[0].mimeType == "image/jpeg" and imgs[0].data.startswith("/9j/")
                await call("photo_select", id="final", source="smoke", ids=ids, revision=index["revision"])
                selected = json.loads((root / "work/job-final/selected.json").read_text(encoding="utf-8"))
                assert [a["id"] for a in selected] == ids
                report, _ = await call("raw_recipe", id="look", exposure=0.4, contrast=-2,
                                       shadows=8, highlights=-20, vibrance=2)
                assert report["state"] == "verified"
                if "CREATIVE_TEST_VIDEO" in os.environ:
                    for start, end, stride, level in [(1,2,1,2),(0,24,3,3),(0,12,1,4)]:
                        ev, sheet = await call("video_sample", start=start, end=end, stride=stride)
                        assert ev["level"] == level and ev["frames"] == list(range(start,end,stride))
                        assert sheet[0].mimeType == "image/jpeg"
                    r, _ = await call("publish_prepare", id="post", platform="test", account="sandbox",
                                      title="Demo", body="test only", visibility="private")
                    assert r["result"]["value"]["uploaded"] is False
                    draft = json.loads((root / "work/job-post/draft.json").read_text())
                    assert draft["media_sha256"] == ev["revision"]
                    print("L2-L4 video sampling and local draft OK")
                print("MCP cull → list → contact sheet → crop → selection → recipe OK")


if __name__ == "__main__":
    asyncio.run(main())
