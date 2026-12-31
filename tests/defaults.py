"""Usage: python tests/defaults.py ./artexfight"""
import argparse
import http.server
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import threading
import time

from demo import Origin, get, port


def check_compose():
    root = Path(__file__).resolve().parents[1]
    compose = (root / "docker-compose.yml").read_text(encoding="utf-8")
    assert "${AF_CONFIG:-./config.example.yaml}:/settings.yaml:ro" in compose
    example = (root / "config.example.yaml").read_text(encoding="utf-8")
    assert re.findall(r"^mode:[ \t]*([^#\s]+)", example, re.M) == ["observe"], \
        "Compose's config.example.yaml must default to observe"


def check_requests(proc, front, dash, data):
    for _ in range(100):
        assert proc.poll() is None, "ArtexFight exited during startup"
        try:
            settings = json.loads(get(dash, "/settings")[1])
            assert settings["mode"] == "observe", settings
            assert get(front, "/", "ARTEX") == (200, b"origin")
            break
        except OSError:
            time.sleep(.05)
    else:
        raise TimeoutError("ArtexFight did not start")

    for path in ("/robots.txt", "/sitemap.xml", "/openapi.json", "/.git/HEAD", "/.env", "/admin"):
        assert get(front, path, "ARTEX") == (200, b"origin"), path

    # Weekly summaries omit campaigns that never diverted a request.
    for _ in range(100):
        for log in data.glob("*.jsonl"):
            for line in log.read_bytes().split(b"\n")[:-1]:
                event = json.loads(line)
                assert event["State"] == "observe" and event["Status"] == 200, event
                if event["Score"] >= 90:
                    return
        time.sleep(.05)
    raise AssertionError("No request reached the default burn threshold")


def run(binary):
    with tempfile.TemporaryDirectory() as tmp, http.server.HTTPServer(("127.0.0.1", 0), Origin) as site:
        front, dash = port(), port()
        while front == dash:
            dash = port()
        cfg = Path(tmp) / "ports.yaml"
        cfg.write_text(f"listen: 127.0.0.1:{front}\ndashboard: 127.0.0.1:{dash}\n", encoding="utf-8")
        env = {k: os.environ[k] for k in ("SystemRoot", "PATH") if k in os.environ}
        env.update(UPSTREAM=f"http://127.0.0.1:{site.server_port}", HOME=tmp, TMP=tmp, TEMP=tmp, TMPDIR=tmp)
        threading.Thread(target=site.serve_forever, daemon=True).start()
        try:
            with subprocess.Popen([str(binary.resolve()), "-config", cfg.name], cwd=tmp, env=env) as proc:
                try:
                    check_requests(proc, front, dash, Path(tmp) / "data")
                finally:
                    proc.terminate()
        finally:
            site.shutdown()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path)
    run(parser.parse_args().binary)
    check_compose()
    print("Binary and Compose default to observe: OK")
