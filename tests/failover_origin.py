"""Private Docker fixture: every accepted POST increments, including replays."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock


class Origin(BaseHTTPRequestHandler):
    count = 0
    held = False
    lock = Lock()

    def do_GET(self):
        with self.lock:
            body = str(self.count).encode() if self.path == "/count" else b"origin-ready"
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        size = int(self.headers.get("Content-Length", "0"))
        if size != len(b"increment") or self.rfile.read(size) != b"increment":
            self.send_error(400)
            return
        with self.lock:
            Origin.count += 1
            hold = self.path == "/hold" and not Origin.held
            if hold:
                Origin.held = True
        if self.path == "/disconnect":
            return
        if hold:
            # Wait for the shield's socket to close. Replays respond immediately.
            self.connection.settimeout(12)
            self.connection.recv(1)
            return
        self.send_response(200)
        self.end_headers()


ThreadingHTTPServer(("127.0.0.1", 3000), Origin).serve_forever()
