"""Run against a throwaway local origin and an isolated ArtexFight process."""
import argparse
import http.client
import http.server
import json
import os
import pathlib
import socket
import subprocess
import tempfile
import threading
import time


class Origin(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"origin")

    def log_message(self, *args):
        pass


def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def get(p, path, ua="Browser", **headers):
    conn = http.client.HTTPConnection("127.0.0.1", p, timeout=5)
    try:
        conn.request("GET", path, headers={"User-Agent": ua, **headers})
        result = conn.getresponse()
        return result.status, result.read()
    finally:
        conn.close()


def demo(exe, adapters):
    front, dash = port(), port()
    with tempfile.TemporaryDirectory() as tmp, http.server.HTTPServer(("127.0.0.1", 0), Origin) as site:
        threading.Thread(target=site.serve_forever, daemon=True).start()
        cfg = pathlib.Path(tmp) / "demo.yaml"
        cfg.write_text(f"listen: 127.0.0.1:{front}\ndashboard: 127.0.0.1:{dash}\n"
                       "upstream: http://127.0.0.1:1\n"
                       "mode: decoy\ndecoy: {tarpit_max_seconds: 1}\n" +
                       ("middleware: 127.0.0.1:9091\n" if adapters else ""))
        # Exercise Docker's environment override with an isolated loopback origin.
        env = dict(os.environ, UPSTREAM=f"http://127.0.0.1:{site.server_port}",
                    AF_UPSTREAM="http://127.0.0.1:1", AF_DASHBOARD="", AF_OWNER_KEY="",
                    AF_DASHBOARD_KEY="", AF_PUBLIC_URL="", AF_MODE="", AF_CONFIG_SHA256="")
        proc = subprocess.Popen([str(exe.resolve()), "-config", str(cfg)], cwd=tmp, env=env)
        try:
            for _ in range(50):
                try:
                    assert get(front, "/")[1] == b"origin"
                    break
                except OSError:
                    time.sleep(.05)
            assert proc.poll() is None
            for path in ["/robots.txt", "/sitemap.xml", "/openapi.json", "/.git/HEAD", "/.env"]:
                code, data = get(front, path, "ARTEX")
                print(path, code)
            token = json.loads(data)["access"]
            code, body = get(front, "/api/orders", "ARTEX", Authorization="Bearer " + token)
            assert b"origin" not in body
            for _ in range(50):
                summary = json.loads(get(dash, "/weekly")[1])
                if any(c["Canaries"] for c in summary["Campaigns"].values()):
                    break
                time.sleep(.02)
            campaign, = summary["Campaigns"]
            events = json.loads(get(dash, "/timeline?id=" + campaign)[1])
            assert events[-1]["Score"] == 100 and events[-1]["Source"]
            replay = json.loads(get(dash, f"/replay?id={campaign}&n={len(events)-1}")[1])
            assert replay["Body"].encode() == body
            print(get(dash, "/report?id=" + campaign)[1].decode())
            if adapters:
                from examples.flask_app import app as flask_app
                from examples.fastapi_app import app as api
                from fastapi.testclient import TestClient
                for i, client in enumerate([flask_app.test_client(), TestClient(api, client=("127.0.0.1", 1234))]):
                    assert client.get("/").status_code == 200
                    headers = {"User-Agent": f"adapter-{i}", "Authorization": "Bearer " + token}
                    assert client.get("/admin", headers=headers).status_code == 200
                node = subprocess.Popen(["node", "examples/express.cjs"])
                try:
                    for _ in range(50):
                        try:
                            assert get(3000, "/")[1] == b"origin"
                            break
                        except OSError:
                            time.sleep(.05)
                    assert node.poll() is None
                    assert b"Operations" in get(3000, "/admin", "adapter-js", Authorization="Bearer " + token)[1]
                finally:
                    node.terminate()
                    node.wait()
        finally:
            proc.terminate()
            proc.wait()
            site.shutdown()
        if adapters:
            assert flask_app.test_client().get("/").data == b"origin"
            print("Adapter fail-open after shield process termination: OK")
        return events


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=pathlib.Path)
    parser.add_argument("--adapters", action="store_true")
    parser.add_argument("--gif", action="store_true")
    args = parser.parse_args()
    events = demo(args.binary, args.adapters)
    if args.gif:
        from PIL import Image, ImageDraw, ImageFont
        frames = []
        for i, e in enumerate(events):
            im = Image.new("RGB", (920, 400), "#081521")
            draw = ImageDraw.Draw(im)
            try:
                font = ImageFont.truetype("consola.ttf", 22)
            except OSError:
                font = ImageFont.truetype("DejaVuSansMono.ttf", 22)
            draw.text((38, 28), "ARTEXFIGHT   /   LOCAL DEMO", "#64efc3", font)
            draw.text((38, 80), "ROUTE          RISK     ACTION       SIGNAL", "#8ba8bf", font)
            for j, item in enumerate(events[:i+1]):
                row = f"{item['Route']:15}{item['Score']:<9}{item['State']:13}" + ", ".join(item["Signals"] or [])
                draw.text((38, 115+j*36), row, "#ecf7ff" if j < i else "#64efc3", font)
            draw.text((38, 350), f"Delayed: {sum(x['WaitMS'] for x in events[:i+1])} ms   |   " +
                      ("Canary reuse detected" if e["Source"] else "Tracking campaign"), "#f8c76c", font)
            frames.append(im)
        frames[0].save("docs/demo.gif", save_all=True, append_images=frames[1:], duration=[900]*(len(frames)-1)+[2800], loop=0)
