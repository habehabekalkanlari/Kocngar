"""Deterministic offline walkthrough: templates vs. a fixture chat provider."""
import http.server
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import threading
import time

from demo import Origin, get, port

NOTE = "The draft lists two backups. The release lists three backups."


class Fixture(Origin):
    def do_POST(self):
        self.rfile.read(int(self.headers["Content-Length"]))
        facts = {
            "fiction": NOTE,
            "next": "Backup history",
            "summary": "Repeated requests were observed. An access review is recommended.",
        }
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps({
            "choices": [{"message": {"content": json.dumps(facts)}}],
            "usage": {"prompt_tokens": 500, "completion_tokens": 60},
        }).encode())


def compare(exe, site, provider, enabled):
    front, dashboard = port(), port()
    env = dict(os.environ, UPSTREAM=f"http://127.0.0.1:{site.server_port}",
               AF_DASHBOARD="", AF_DASHBOARD_KEY="", AF_PUBLIC_URL="", AF_MODE="", AF_CONFIG_SHA256="",
               AF_OWNER_KEY="", AF_FIXTURE_TOKEN="local-only-not-a-provider-secret")
    settings = {
        "mode": "decoy",
        "listen": f"127.0.0.1:{front}",
        "dashboard": f"127.0.0.1:{dashboard}",
        "decoy": {"tarpit_max_seconds": 1},
        "llm": {"enabled": enabled, "provider": "local", "model": "fixture",
                "api_key_env": "AF_FIXTURE_TOKEN",
                "base_url": f"http://127.0.0.1:{provider.server_port}"},
    }
    with tempfile.TemporaryDirectory() as directory:
        cfg = pathlib.Path(directory, "demo.yaml")
        cfg.write_text(json.dumps(settings), encoding="utf-8")
        proc = subprocess.Popen([str(exe), "-config", str(cfg)], cwd=directory, env=env)
        try:
            for _ in range(60):
                try:
                    if get(front, "/")[1] == b"origin":
                        break
                except OSError:
                    time.sleep(.05)
            else:
                raise RuntimeError("proxy failed to start")
            for route in ["/robots.txt", "/sitemap.xml", "/openapi.json"]:
                get(front, route)
            start = time.monotonic()
            get(front, "/.git/HEAD")
            token = json.loads(get(front, "/.env")[1])["access"]
            get(front, "/api/orders", Authorization="Bearer " + token)
            _, body = get(front, "/backup")
            elapsed = time.monotonic() - start
            overview = json.loads(get(dashboard, "/weekly")[1])
            status = json.loads(get(dashboard, "/llm")[1])
            assert (NOTE.encode() in body) == enabled
            assert overview["Overview"]["Canaries"] == 1
            print("fixture" if enabled else "templates",
                  f"observed span={elapsed:.2f}s; marker reuse=1; follow-ups=3;",
                  f"provider calls={status['Calls']}; generated note={enabled}")
            if enabled:
                print(NOTE)
        finally:
            proc.terminate()
            proc.wait()


if __name__ == "__main__":
    binary = pathlib.Path(sys.argv[1]).resolve()
    with http.server.HTTPServer(("127.0.0.1", 0), Origin) as origin, \
            http.server.HTTPServer(("127.0.0.1", 0), Fixture) as fixture:
        for server in (origin, fixture):
            threading.Thread(target=server.serve_forever, daemon=True).start()
        for flag in (False, True):
            compare(binary, origin, fixture, flag)
        origin.shutdown()
        fixture.shutdown()
