"""Loopback decision adapters; install httpx and your chosen web framework."""
import httpx

FIELDS = ("user-agent", "accept-language", "sec-ch-ua", "referer",
          "authorization", "x-api-key", "cookie")


def _check(port, peer, method, path, headers):
    selected = {k: headers[k] for k in FIELDS if k in headers}
    selected["x-af-peer"] = peer
    url = f"http://127.0.0.1:{int(port)}/" + path.lstrip("/")
    try:
        result = httpx.request(method, url, headers=selected, trust_env=False,
                               timeout=33, follow_redirects=False)
        if result.status_code < 500:
            return result
    except (httpx.HTTPError, httpx.InvalidURL, UnicodeError):
        return None


def flask(app, port=9091):
    from flask import request, after_this_request, Response

    @app.before_request
    def shield():
        result = _check(port, request.remote_addr, request.method,
                        request.full_path, request.headers)
        if result is None:
            return None
        if result.status_code != 204:
            headers = [(k, v) for k, v in result.headers.multi_items()
                       if k not in ("connection", "content-length",
                                    "content-encoding", "transfer-encoding")]
            return Response(result.content, result.status_code, headers)

        @after_this_request
        def session(response):
            for cookie in result.headers.get_list("set-cookie"):
                response.headers["Cache-Control"] = "private, no-store"
                response.headers.add("Set-Cookie", cookie)
            return response


def fastapi(app, port=9091):
    from starlette.concurrency import run_in_threadpool
    from starlette.responses import Response

    @app.middleware("http")
    async def shield(request, call_next):
        raw = request.scope.get("raw_path", request.url.path.encode())
        path = (raw + b"?" + request.scope["query_string"]).decode("latin1")
        result = await run_in_threadpool(_check, port, request.client.host,
                                         request.method, path, request.headers)
        if result is None or result.status_code == 204:
            response = await call_next(request)
        else:
            response = Response(result.content, result.status_code)
            for name, value in result.headers.items():
                if name not in ("set-cookie", "connection", "transfer-encoding",
                                "content-encoding", "content-length"):
                    response.headers[name] = value
        if result is not None:
            for cookie in result.headers.get_list("set-cookie"):
                response.headers["Cache-Control"] = "private, no-store"
                response.headers.append("set-cookie", cookie)
        return response
