"""Use a synthetic pattern and discard the private test folder after verification."""
import os
from pathlib import Path
import subprocess
import tempfile

ffmpeg = str(Path(os.environ["CREATIVE_FFMPEG"]).resolve(strict=True))
with tempfile.TemporaryDirectory() as tmp:
    movie = str(Path(tmp) / "pattern.mp4")
    subprocess.run([ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i",
                    "testsrc=size=360x240:rate=12", "-t", "2", "-c:v", "mpeg4", "-q:v", "3",
                    "-movflags", "faststart", "-n", movie], check=True)
    env = {**os.environ, "CREATIVE_TEST_VIDEO": movie, "CREATIVE_FFMPEG": ffmpeg}
    subprocess.run(["go","test","-count=1","-run","TestFFmpeg","-v","./video"], env=env, check=True)
    if env.get("CREATIVE_MCP_PYTHON"):
        subprocess.run([env["CREATIVE_MCP_PYTHON"], "-B", "scripts/check-mcp.py"], env=env, check=True)
